package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"avtoplaneta/pkg/logger"
	"messaging-service/internal/domain"
)

const (
	dromListPath         = "/personal/messaging/inbox-list?ajax=1&fromIndex=0&count=50&list=personal"
	dromViewPathFormat   = "/personal/messaging/view?dialogId=%s&json=true&flat-layout=false&ajax=1"
	dromPostPathFormat   = "/personal/messaging/view?dialogId=%s&ajax=1"
	dromSignPath         = "/sign"
	dromLoginPostPath    = "/sign?login_by_password=1"
	dromMaxBodyBytes     = 5 << 20
	dromPendingLoginTTL  = 5 * time.Minute
	dromPendingKeyPrefix = "drom:login:pending:"
)

var (
	bulletinMetaRegex = regexp.MustCompile(`bulletin:(\d+)`)
	bulletinJSONRegex = regexp.MustCompile(`["']bullId["']\s*:\s*(\d+)`)
)

type dromPendingLogin struct {
	Cookies      []SessionCookie   `json:"cookies"`
	ActionURL    string            `json:"action_url"`
	CodeField    string            `json:"code_field"`
	HiddenFields map[string]string `json:"hidden_fields"`
	Referer      string            `json:"referer"`
	ExpiresAt    time.Time         `json:"expires_at"`
}

func (s *messagingService) dromURL(path string) string {
	base := strings.TrimRight(s.dromBaseURL, "/")
	if base == "" {
		base = "https://my.drom.ru"
	}
	if path == "" {
		return base
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base + path
}

func (s *messagingService) newDromHTTPClient(jar http.CookieJar, timeout time.Duration) *http.Client {
	return &http.Client{
		Jar:       jar,
		Timeout:   timeout,
		Transport: s.dromTransport,
	}
}

func pendingDromLoginKey(cleanLogin string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(cleanLogin))))
	return dromPendingKeyPrefix + hex.EncodeToString(sum[:])
}

func (s *messagingService) savePendingDromLogin(ctx context.Context, cleanLogin string, pending dromPendingLogin) {
	key := pendingDromLoginKey(cleanLogin)
	if s.redis != nil {
		payload, err := json.Marshal(pending)
		if err == nil {
			if redisErr := s.redis.Set(ctx, key, payload, dromPendingLoginTTL).Err(); redisErr == nil {
				return
			} else {
				slog.WarnContext(ctx, "Failed to save pending Drom 2FA session in Redis, using in-memory fallback", logger.Err(redisErr))
			}
		} else {
			slog.WarnContext(ctx, "Failed to marshal pending Drom 2FA session", logger.Err(err))
		}
	}

	s.dromPendingMu.Lock()
	defer s.dromPendingMu.Unlock()
	if s.dromPending == nil {
		s.dromPending = make(map[string]dromPendingLogin)
	}
	s.dromPending[key] = pending
}

func (s *messagingService) loadPendingDromLogin(ctx context.Context, cleanLogin string) (dromPendingLogin, bool) {
	key := pendingDromLoginKey(cleanLogin)
	if s.redis != nil {
		raw, err := s.redis.Get(ctx, key).Bytes()
		if err == nil {
			var pending dromPendingLogin
			if unmarshalErr := json.Unmarshal(raw, &pending); unmarshalErr == nil {
				if !time.Now().After(pending.ExpiresAt) {
					return pending, true
				}
			}
		}
	}

	s.dromPendingMu.Lock()
	defer s.dromPendingMu.Unlock()
	if s.dromPending == nil {
		return dromPendingLogin{}, false
	}
	pending, ok := s.dromPending[key]
	if !ok {
		return dromPendingLogin{}, false
	}
	if time.Now().After(pending.ExpiresAt) {
		delete(s.dromPending, key)
		return dromPendingLogin{}, false
	}
	return pending, true
}

func (s *messagingService) deletePendingDromLogin(ctx context.Context, cleanLogin string) {
	key := pendingDromLoginKey(cleanLogin)
	if s.redis != nil {
		if err := s.redis.Del(ctx, key).Err(); err != nil {
			slog.WarnContext(ctx, "Failed to delete pending Drom 2FA session from Redis", logger.Err(err))
		}
	}

	s.dromPendingMu.Lock()
	if s.dromPending != nil {
		delete(s.dromPending, key)
	}
	s.dromPendingMu.Unlock()
}

func (s *messagingService) readSessionFile() (*SessionData, error) {
	s.dromMu.RLock()
	data, err := os.ReadFile(s.sessionFile)
	s.dromMu.RUnlock()
	if err != nil {
		return nil, fmt.Errorf("failed to read drom session: %w", err)
	}

	var session SessionData
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("failed to parse drom session: %w", err)
	}
	return &session, nil
}

func (s *messagingService) writeSessionAtomic(data []byte) error {
	s.dromMu.Lock()
	defer s.dromMu.Unlock()

	dir := filepath.Dir(s.sessionFile)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0750); err != nil {
			return fmt.Errorf("create session dir: %w", err)
		}
	}

	tmp, err := os.CreateTemp(dir, ".drom_session.*.tmp")
	if err != nil {
		return fmt.Errorf("create temp session file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp session file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp session file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp session file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp session file: %w", err)
	}
	if err := os.Rename(tmpPath, s.sessionFile); err != nil {
		return fmt.Errorf("rename temp session file: %w", err)
	}
	cleanup = false
	return nil
}

func validateDromHTTPResponse(resp *http.Response, body []byte) error {
	if resp != nil {
		if resp.Header.Get("X-Bottopotamus-Verify") != "" {
			return errors.New("drom anti-bot verification required (x-bottopotamus-verify)")
		}
		if resp.Request != nil && resp.Request.URL != nil {
			finalPath := strings.ToLower(resp.Request.URL.Path)
			if strings.Contains(finalPath, "/sign") || strings.Contains(finalPath, "/verify") {
				return errors.New("drom session expired or verification required (redirected to login/captcha)")
			}
		}
	}

	lower := strings.ToLower(string(bytes.TrimSpace(body)))
	if strings.HasPrefix(lower, "<!doctype") || strings.HasPrefix(lower, "<html") {
		return errors.New("drom returned full HTML page instead of API data (session expired)")
	}
	if strings.Contains(lower, `action="/sign"`) ||
		strings.Contains(lower, "login_by_password") ||
		strings.Contains(lower, `name="csrftoken"`) ||
		strings.Contains(lower, `name='csrftoken'`) ||
		strings.Contains(lower, "g-recaptcha-response") {
		return errors.New("drom returned login/captcha page (session expired)")
	}
	return nil
}

func (s *messagingService) makeDromRequestWithCookies(ctx context.Context, reqURL string, cookies []SessionCookie) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", DromUserAgent)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	for _, cookie := range cookies {
		req.AddCookie(&http.Cookie{
			Name:  cookie.Name,
			Value: cookie.Value,
		})
	}

	client := s.newDromHTTPClient(nil, 15*time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, dromMaxBodyBytes))
	if readErr != nil {
		return nil, fmt.Errorf("read drom response: %w", readErr)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("drom API returned status: %d", resp.StatusCode)
	}

	if err := validateDromHTTPResponse(resp, body); err != nil {
		return nil, err
	}

	return body, nil
}

func (s *messagingService) makeDromRequest(ctx context.Context, reqURL string) ([]byte, error) {
	session, err := s.readSessionFile()
	if err != nil {
		return nil, err
	}
	return s.makeDromRequestWithCookies(ctx, reqURL, session.Cookies)
}

func (s *messagingService) verifyDromCookies(ctx context.Context, cookies []SessionCookie) (int, error) {
	if len(cookies) == 0 {
		return 0, errors.New("empty drom cookies")
	}
	body, err := s.makeDromRequestWithCookies(ctx, s.dromURL(dromListPath), cookies)
	if err != nil {
		return 0, err
	}

	var response InboxListResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return 0, fmt.Errorf("failed to parse drom briefs during verification: %w", err)
	}
	return len(response.Briefs), nil
}

func (s *messagingService) GetDromBriefs(ctx context.Context) ([]domain.DromDialog, error) {
	body, err := s.makeDromRequest(ctx, s.dromURL(dromListPath))
	if err != nil {
		return nil, err
	}

	var response InboxListResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse briefs: %w", err)
	}

	dialogs := make([]domain.DromDialog, 0, len(response.Briefs))
	for _, brief := range response.Briefs {
		dialog := domain.DromDialog{
			ID:           int64(brief.DialogID),
			DialogID:     strconv.Itoa(brief.DialogID),
			Interlocutor: brief.Interlocutor,
			IsUnread:     brief.IsUnread,
		}

		if brief.LastMessageDate > 0 {
			dialog.LastMessageAt = time.Unix(brief.LastMessageDate, 0).Format("2006-01-02 15:04:05")
		}

		if brief.HTML != "" {
			parseBriefHTML(brief.HTML, &dialog)
		}

		dialogs = append(dialogs, dialog)
	}

	return dialogs, nil
}

func (s *messagingService) GetDromMessages(ctx context.Context, dialogID string) ([]domain.DromMessage, *domain.DromDialog, error) {
	reqURL := s.dromURL(fmt.Sprintf(dromViewPathFormat, url.QueryEscape(dialogID)))
	body, err := s.makeDromRequest(ctx, reqURL)
	if err != nil {
		return nil, nil, err
	}

	var apiResp DromApiResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		bodyStr := string(body)
		if !strings.Contains(bodyStr, "bzr-dialog") && !strings.Contains(bodyStr, "message-item") {
			return nil, nil, fmt.Errorf("unexpected non-JSON response from drom: %w", err)
		}
		apiResp.DialogHTML = bodyStr
	}

	dialogIDInt, _ := strconv.ParseInt(dialogID, 10, 64)
	dialogMeta := &domain.DromDialog{
		ID:           dialogIDInt,
		DialogID:     dialogID,
		Interlocutor: apiResp.Interlocutor,
	}

	if apiResp.HeaderHTML != "" {
		parseDromHeaderHTML(apiResp.HeaderHTML, dialogMeta)
	}

	messages := extractDromMessagesFromHTML(ctx, apiResp.DialogHTML, dialogMeta.Interlocutor)
	for i := range messages {
		messages[i].DialogID = dialogID
	}

	if dialogMeta.BulletinID == "" && apiResp.DialogHTML != "" {
		if m := bulletinMetaRegex.FindStringSubmatch(apiResp.DialogHTML); len(m) > 1 {
			dialogMeta.BulletinID = m[1]
		} else if m := bulletinJSONRegex.FindStringSubmatch(apiResp.DialogHTML); len(m) > 1 {
			dialogMeta.BulletinID = m[1]
		}
	}

	return messages, dialogMeta, nil
}

func (s *messagingService) SendDromMessage(ctx context.Context, dialogID string, content string) (*domain.DromMessage, error) {
	msgID, err := s.sendDromMessageToAPI(ctx, dialogID, content)
	if err != nil {
		return nil, err
	}

	messageIDStr := strconv.FormatInt(time.Now().Unix(), 10)
	if msgID > 0 {
		messageIDStr = strconv.FormatInt(msgID, 10)
	}

	now := time.Now()
	message := domain.DromMessage{
		ID:        now.UnixNano(),
		DialogID:  dialogID,
		MessageID: messageIDStr,
		Author:    "Я",
		Direction: "outgoing",
		Time:      now.Format("15:04"),
		Text:      content,
		IsRead:    true,
		CreatedAt: now.Format("2006-01-02T15:04:05Z"),
	}

	return &message, nil
}

func (s *messagingService) sendDromMessageToAPI(ctx context.Context, dialogID, text string) (int64, error) {
	session, err := s.readSessionFile()
	if err != nil {
		return 0, err
	}

	postURL := s.dromURL(fmt.Sprintf(dromPostPathFormat, url.QueryEscape(dialogID)))
	originURL := s.dromURL("")
	refererURL := s.dromURL(fmt.Sprintf("/personal/messaging/view?dialogId=%s", url.QueryEscape(dialogID)))

	formData := url.Values{}
	formData.Set("dialogId", dialogID)
	formData.Set("message", text)
	formData.Set("post", "Отправить")
	formData.Set("ajax", "1")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL, strings.NewReader(formData.Encode()))
	if err != nil {
		return 0, err
	}

	req.Header.Set("User-Agent", DromUserAgent)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("Origin", originURL)
	req.Header.Set("Referer", refererURL)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	for _, cookie := range session.Cookies {
		req.AddCookie(&http.Cookie{
			Name:  cookie.Name,
			Value: cookie.Value,
		})
	}

	client := s.newDromHTTPClient(nil, 15*time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("network error sending message to drom: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if readErr != nil {
		return 0, fmt.Errorf("read drom response: %w", readErr)
	}

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("drom post message returned status %d", resp.StatusCode)
	}

	if err := validateDromHTTPResponse(resp, bodyBytes); err != nil {
		return 0, err
	}

	var result struct {
		StatusCode      int    `json:"statusCode"`
		SendingStatus   string `json:"sendingStatus"`
		LatestMessageId int64  `json:"latestMessageId"`
		Error           string `json:"error"`
	}

	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return 0, fmt.Errorf("drom returned non-JSON response: %w", err)
	}

	if result.StatusCode != 0 && result.StatusCode != 200 {
		errMsg := result.Error
		if errMsg == "" {
			errMsg = fmt.Sprintf("status %d", result.StatusCode)
		}
		return 0, fmt.Errorf("drom rejected message: %s", errMsg)
	}
	return result.LatestMessageId, nil
}

func (s *messagingService) GetDromAuthStatus(ctx context.Context) (map[string]interface{}, error) {
	session, err := s.readSessionFile()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]interface{}{
				"authenticated": false,
				"error":         "Файл сессии drom_session.json не найден",
			}, nil
		}
		return map[string]interface{}{
			"authenticated": false,
			"error":         "Некорректный формат сессии",
		}, nil
	}

	if len(session.Cookies) == 0 {
		return map[string]interface{}{
			"authenticated": false,
			"error":         "Некорректный формат сессии",
		}, nil
	}

	dialogsCount, verifyErr := s.verifyDromCookies(ctx, session.Cookies)
	if verifyErr != nil {
		return map[string]interface{}{
			"authenticated": false,
			"error":         fmt.Sprintf("Ошибка проверки сессии: %v", verifyErr),
		}, nil
	}

	return map[string]interface{}{
		"authenticated": true,
		"dialogs_count": dialogsCount,
		"checked_at":    time.Now().Format("2006-01-02 15:04:05"),
	}, nil
}

func (s *messagingService) SaveDromSession(ctx context.Context, rawSession []byte) error {
	cookies := parseDromCookies(rawSession)
	if len(cookies) == 0 {
		return errors.New("не удалось распознать cookies в переданных данных (скопируйте строку с ring=... или json)")
	}

	dialogsCount, verifyErr := s.verifyDromCookies(ctx, cookies)
	if verifyErr != nil {
		return fmt.Errorf("Drom не принял переданные cookies (проверьте, что сессия активна и скопирован ключ ring): %w", verifyErr)
	}

	session := SessionData{Cookies: cookies}
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return err
	}

	if err := s.writeSessionAtomic(data); err != nil {
		return fmt.Errorf("ошибка записи %s: %w", s.sessionFile, err)
	}

	slog.InfoContext(ctx, "Drom session successfully verified and saved", slog.Int("dialogs_count", dialogsCount))
	return nil
}

func (s *messagingService) LoginDrom(ctx context.Context, login, password, code string) (map[string]interface{}, error) {
	cleanLogin := normalizeDromLogin(login)
	trimmedCode := strings.TrimSpace(code)

	if trimmedCode != "" {
		return s.submitDromTwoFactorCode(ctx, cleanLogin, trimmedCode)
	}

	s.deletePendingDromLogin(ctx, cleanLogin)

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("init cookie jar: %w", err)
	}
	client := s.newDromHTTPClient(jar, 20*time.Second)

	signURL := s.dromURL(dromSignPath)
	req1, err := http.NewRequestWithContext(ctx, http.MethodGet, signURL, nil)
	if err != nil {
		return nil, err
	}
	req1.Header.Set("User-Agent", DromUserAgent)
	req1.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req1.Header.Set("Accept-Language", "ru-RU,ru;q=0.9,en-US;q=0.8,en;q=0.7")

	resp1, err := client.Do(req1)
	if err != nil {
		return nil, fmt.Errorf("ошибка запроса страницы входа: %w", err)
	}
	body1, readErr1 := io.ReadAll(io.LimitReader(resp1.Body, dromMaxBodyBytes))
	closeErr1 := resp1.Body.Close()
	if readErr1 != nil {
		return nil, fmt.Errorf("ошибка чтения страницы входа: %w", readErr1)
	}
	if closeErr1 != nil {
		slog.WarnContext(ctx, "Failed to close Drom sign GET response body", logger.Err(closeErr1))
	}

	body1Str := decodeDromBody(body1, resp1.Header.Get("Content-Type"))
	doc1, _ := goquery.NewDocumentFromReader(strings.NewReader(body1Str))

	if isDromCaptchaChallenge(resp1, body1Str, doc1) {
		slog.WarnContext(ctx, "Drom login GET redirected to captcha challenge", slog.String("url", resp1.Request.URL.String()))
		return map[string]interface{}{
			"success":          false,
			"captcha_required": true,
			"error":            "Drom заблокировал страницу входа проверкой от ботов (reCAPTCHA). Автоматический вход по логину/паролю заблокирован сервером Drom. Пожалуйста, используйте вкладку «Вставка Cookie» — это занимает 30 секунд и надёжно работает.",
		}, nil
	}

	csrfToken := extractCSRFTokenFromBody(body1, doc1)
	if csrfToken == "" {
		return map[string]interface{}{
			"success": false,
			"error":   "Не удалось получить CSRF токен со страницы входа Drom (страница защищена капчей). Воспользуйтесь вкладкой «Вставка Cookie».",
		}, nil
	}

	formData := url.Values{}
	formData.Set("csrfToken", csrfToken)
	formData.Set("radio", "sign")
	formData.Set("sign", cleanLogin)
	formData.Set("password", strings.TrimSpace(password))
	formData.Set("login_by_password", "1")

	loginPostURL := s.dromURL(dromLoginPostPath)
	req2, err := http.NewRequestWithContext(ctx, http.MethodPost, loginPostURL, strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, err
	}
	req2.Header.Set("User-Agent", DromUserAgent)
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.Header.Set("Origin", s.dromURL(""))
	req2.Header.Set("Referer", signURL)
	req2.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req2.Header.Set("Accept-Language", "ru-RU,ru;q=0.9,en-US;q=0.8,en;q=0.7")

	resp2, err := client.Do(req2)
	if err != nil {
		return nil, fmt.Errorf("ошибка отправки данных авторизации: %w", err)
	}
	body2, readErr2 := io.ReadAll(io.LimitReader(resp2.Body, dromMaxBodyBytes))
	closeErr2 := resp2.Body.Close()
	if readErr2 != nil {
		return nil, fmt.Errorf("ошибка чтения ответа авторизации: %w", readErr2)
	}
	if closeErr2 != nil {
		slog.WarnContext(ctx, "Failed to close Drom login POST response body", logger.Err(closeErr2))
	}

	return s.finalizeDromLoginResponse(ctx, cleanLogin, jar, resp2, body2)
}

func (s *messagingService) submitDromTwoFactorCode(ctx context.Context, cleanLogin, code string) (map[string]interface{}, error) {
	pending, ok := s.loadPendingDromLogin(ctx, cleanLogin)
	if !ok {
		return map[string]interface{}{
			"success": false,
			"error":   "Сессия подтверждения истекла. Нажмите «Войти в Drom» ещё раз для получения нового кода.",
		}, nil
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("init 2FA cookie jar: %w", err)
	}

	httpCookies := make([]*http.Cookie, 0, len(pending.Cookies))
	for _, c := range pending.Cookies {
		httpCookies = append(httpCookies, &http.Cookie{
			Name:  c.Name,
			Value: c.Value,
		})
	}
	for _, target := range []string{pending.ActionURL, s.dromURL("")} {
		if strings.TrimSpace(target) == "" {
			continue
		}
		if parsedURL, parseErr := url.Parse(target); parseErr == nil && parsedURL.Scheme != "" && parsedURL.Host != "" {
			jar.SetCookies(parsedURL, httpCookies)
		}
	}

	formData := url.Values{}
	for k, v := range pending.HiddenFields {
		formData.Set(k, v)
	}
	codeField := pending.CodeField
	if codeField == "" {
		codeField = "code"
	}
	formData.Set(codeField, code)

	actionURL := pending.ActionURL
	if actionURL == "" {
		actionURL = s.dromURL(dromLoginPostPath)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, actionURL, strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, err
	}

	origin := s.dromURL("")
	if parsedAction, parseErr := url.Parse(actionURL); parseErr == nil && parsedAction.Scheme != "" && parsedAction.Host != "" {
		origin = parsedAction.Scheme + "://" + parsedAction.Host
	}
	referer := pending.Referer
	if referer == "" {
		referer = actionURL
	}

	req.Header.Set("User-Agent", DromUserAgent)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", origin)
	req.Header.Set("Referer", referer)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "ru-RU,ru;q=0.9,en-US;q=0.8,en;q=0.7")

	client := s.newDromHTTPClient(jar, 20*time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ошибка отправки кода подтверждения: %w", err)
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, dromMaxBodyBytes))
	closeErr := resp.Body.Close()
	if readErr != nil {
		return nil, fmt.Errorf("ошибка чтения ответа подтверждения: %w", readErr)
	}
	if closeErr != nil {
		slog.WarnContext(ctx, "Failed to close Drom 2FA POST response body", logger.Err(closeErr))
	}

	return s.finalizeDromLoginResponse(ctx, cleanLogin, jar, resp, body)
}

func (s *messagingService) finalizeDromLoginResponse(ctx context.Context, cleanLogin string, jar http.CookieJar, resp *http.Response, body []byte) (map[string]interface{}, error) {
	bodyStr := decodeDromBody(body, resp.Header.Get("Content-Type"))
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(bodyStr))

	finalURL := ""
	finalPath := ""
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
		finalPath = strings.ToLower(resp.Request.URL.Path)
	}

	slog.InfoContext(ctx, "Drom login POST response received",
		slog.Int("status", resp.StatusCode),
		slog.String("final_url", finalURL),
	)

	if isDromCaptchaChallenge(resp, bodyStr, doc) {
		slog.WarnContext(ctx, "Drom login POST triggered captcha challenge", slog.String("final_url", finalURL))
		return map[string]interface{}{
			"success":          false,
			"captcha_required": true,
			"error":            "Drom заблокировал вход проверкой от ботов (reCAPTCHA). Пожалуйста, используйте вкладку «Вставка Cookie».",
		}, nil
	}

	sessionCookies, hasAuthCookie, _ := inspectSessionCookiesForURL(jar, finalURL, s.dromURL(""))
	if hasAuthCookie && !strings.Contains(finalPath, "/sign") && !strings.Contains(finalPath, "/verify") {
		dialogsCount, verifyErr := s.verifyDromCookies(ctx, sessionCookies)
		if verifyErr == nil {
			sessionData := SessionData{Cookies: sessionCookies}
			data, marshalErr := json.MarshalIndent(sessionData, "", "  ")
			if marshalErr != nil {
				return nil, fmt.Errorf("ошибка сериализации сессии Drom: %w", marshalErr)
			}
			if writeErr := s.writeSessionAtomic(data); writeErr != nil {
				return nil, fmt.Errorf("ошибка сохранения сессии Drom: %w", writeErr)
			}
			s.deletePendingDromLogin(ctx, cleanLogin)
			slog.InfoContext(ctx, "Drom password login succeeded and verified", slog.Int("dialogs_count", dialogsCount))

			return map[string]interface{}{
				"success": true,
				"message": "Успешная авторизация на Drom",
			}, nil
		}
		slog.WarnContext(ctx, "Drom login auth cookies failed verification",
			logger.Err(verifyErr),
			slog.String("final_url", finalURL),
		)
	}

	if doc != nil {
		if errMsg := strings.TrimSpace(doc.Find("#sign_errors, #password_errors, #code_errors, .formError.controlErrors").First().Text()); errMsg != "" {
			return map[string]interface{}{
				"success": false,
				"error":   errMsg,
			}, nil
		}
		if banner := strings.TrimSpace(doc.Find(".notification-banner__title-l, .notification-banner_alert, .sign-form-banner").First().Text()); banner != "" {
			desc := strings.TrimSpace(doc.Find(".notification-banner__content").First().Text())
			if desc != "" && desc != banner {
				banner = banner + ". " + desc
			}
			return map[string]interface{}{
				"success": false,
				"error":   banner,
			}, nil
		}
	}

	var reqURL *url.URL
	if resp.Request != nil {
		reqURL = resp.Request.URL
	}
	if challenge, ok := extractDromCodeForm(reqURL, doc, bodyStr); ok {
		s.savePendingDromLogin(ctx, cleanLogin, dromPendingLogin{
			Cookies:      sessionCookies,
			ActionURL:    challenge.ActionURL,
			CodeField:    challenge.CodeField,
			HiddenFields: challenge.HiddenFields,
			Referer:      finalURL,
			ExpiresAt:    time.Now().Add(dromPendingLoginTTL),
		})
		return map[string]interface{}{
			"success":   false,
			"need_code": true,
			"message":   "Требуется подтверждение входа (введите код из SMS или приложения Drom)",
		}, nil
	}

	return map[string]interface{}{
		"success": false,
		"error":   "Не удалось войти на Drom. Проверьте правильность введённых данных или воспользуйтесь авторизацией по Cookie.",
	}, nil
}
