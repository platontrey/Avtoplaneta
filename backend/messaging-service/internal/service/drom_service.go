package service

import (
	"bytes"
	"context"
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
	"golang.org/x/net/html/charset"

	"messaging-service/internal/domain"
)

var (
	bulletinMetaRegex = regexp.MustCompile(`bulletin:(\d+)`)
	bulletinJSONRegex = regexp.MustCompile(`["']bullId["']\s*:\s*(\d+)`)
)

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
	if resp != nil && resp.Request != nil && resp.Request.URL != nil {
		finalPath := strings.ToLower(resp.Request.URL.Path)
		if strings.Contains(finalPath, "/sign") || strings.Contains(finalPath, "/verify") {
			return errors.New("drom session expired or verification required (redirected to login/captcha)")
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

func (s *messagingService) makeDromRequest(ctx context.Context, reqURL string) ([]byte, error) {
	session, err := s.readSessionFile()
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", DromUserAgent)
	for _, cookie := range session.Cookies {
		req.AddCookie(&http.Cookie{
			Name:  cookie.Name,
			Value: cookie.Value,
		})
	}

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	if err != nil {
		return nil, fmt.Errorf("read drom response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("drom API returned status: %d", resp.StatusCode)
	}

	if err := validateDromHTTPResponse(resp, body); err != nil {
		return nil, err
	}

	return body, nil
}

func (s *messagingService) GetDromBriefs(ctx context.Context) ([]domain.DromDialog, error) {
	body, err := s.makeDromRequest(ctx, DromListURL)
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
	reqURL := fmt.Sprintf(DromViewURL, url.QueryEscape(dialogID))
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

	postURL := fmt.Sprintf("https://my.drom.ru/personal/messaging/view?dialogId=%s&ajax=1", url.QueryEscape(dialogID))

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
	req.Header.Set("Origin", "https://my.drom.ru")
	req.Header.Set("Referer", fmt.Sprintf("https://my.drom.ru/personal/messaging/view?dialogId=%s", url.QueryEscape(dialogID)))
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	for _, cookie := range session.Cookies {
		req.AddCookie(&http.Cookie{
			Name:  cookie.Name,
			Value: cookie.Value,
		})
	}

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("network error sending message to drom: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return 0, fmt.Errorf("read drom response: %w", err)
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

	body, err := s.makeDromRequest(ctx, DromListURL)
	if err != nil {
		return map[string]interface{}{
			"authenticated": false,
			"error":         fmt.Sprintf("Ошибка проверки сессии: %v", err),
		}, nil
	}

	var response InboxListResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return map[string]interface{}{
			"authenticated": false,
			"error":         "Сессия Drom истекла или недействительна",
		}, nil
	}

	return map[string]interface{}{
		"authenticated": true,
		"dialogs_count": len(response.Briefs),
		"checked_at":    time.Now().Format("2006-01-02 15:04:05"),
	}, nil
}

func (s *messagingService) SaveDromSession(ctx context.Context, rawSession []byte) error {
	cookies := parseDromCookies(rawSession)
	if len(cookies) == 0 {
		return errors.New("не удалось распознать cookies в переданных данных (скопируйте строку с ring=... или json)")
	}

	session := SessionData{Cookies: cookies}
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return err
	}

	if err := s.writeSessionAtomic(data); err != nil {
		return fmt.Errorf("ошибка записи %s: %w", s.sessionFile, err)
	}

	body, err := s.makeDromRequest(ctx, DromListURL)
	if err != nil {
		return fmt.Errorf("сессия сохранена, но Drom не принял её (проверьте, что сессия активна): %w", err)
	}

	var response InboxListResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return errors.New("сессия сохранена, но Drom вернул недействительный ответ (возможно, не скопирован ключ ring или сессия истекла)")
	}

	slog.InfoContext(ctx, "Drom session successfully verified", slog.Int("dialogs_count", len(response.Briefs)))
	return nil
}

func (s *messagingService) LoginDrom(ctx context.Context, login, password, code string) (map[string]interface{}, error) {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar:     jar,
		Timeout: 20 * time.Second,
	}

	req1, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://my.drom.ru/sign", nil)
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
	body1, _ := io.ReadAll(resp1.Body)
	resp1.Body.Close()

	finalURL1 := resp1.Request.URL.String()
	if strings.Contains(resp1.Request.URL.Path, "verify") || strings.Contains(finalURL1, "/verify") {
		slog.WarnContext(ctx, "Drom login redirected to captcha challenge", slog.String("url", finalURL1))
		return map[string]interface{}{
			"success":          false,
			"captcha_required": true,
			"error":            "Drom заблокировал страницу входа проверкой от ботов (reCAPTCHA). Автоматический вход по логину/паролю заблокирован сервером Drom. Пожалуйста, используйте вкладку «Вставка Cookie» — это занимает 30 секунд и надёжно работает.",
		}, nil
	}

	doc1, _ := goquery.NewDocumentFromReader(bytes.NewReader(body1))
	csrfToken := extractCSRFTokenFromBody(body1, doc1)

	if csrfToken == "" {
		if doc1 != nil && doc1.Find("input[name='g-recaptcha-response'], #send-button, .captcha").Length() > 0 {
			return map[string]interface{}{
				"success":          false,
				"captcha_required": true,
				"error":            "Drom заблокировал страницу входа проверкой reCAPTCHA. Программный вход через логин/пароль заблокирован. Пожалуйста, воспользуйтесь авторизацией по Cookie (вкладка «Вставка Cookie»).",
			}, nil
		}
		return map[string]interface{}{
			"success": false,
			"error":   "Не удалось получить CSRF токен со страницы входа Drom (страница защищена капчей). Воспользуйтесь вкладкой «Вставка Cookie».",
		}, nil
	}

	cleanLogin := strings.TrimSpace(login)
	if strings.ContainsAny(cleanLogin, " ()-") {
		cleanLogin = strings.ReplaceAll(cleanLogin, " ", "")
		cleanLogin = strings.ReplaceAll(cleanLogin, "-", "")
		cleanLogin = strings.ReplaceAll(cleanLogin, "(", "")
		cleanLogin = strings.ReplaceAll(cleanLogin, ")", "")
	}

	formData := url.Values{}
	formData.Set("csrfToken", csrfToken)
	formData.Set("radio", "sign")
	formData.Set("sign", cleanLogin)
	formData.Set("password", strings.TrimSpace(password))
	formData.Set("login_by_password", "1")
	if code != "" {
		formData.Set("code", strings.TrimSpace(code))
	}

	req2, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://my.drom.ru/sign?login_by_password=1", strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, err
	}
	req2.Header.Set("User-Agent", DromUserAgent)
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.Header.Set("Origin", "https://my.drom.ru")
	req2.Header.Set("Referer", "https://my.drom.ru/sign")
	req2.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req2.Header.Set("Accept-Language", "ru-RU,ru;q=0.9,en-US;q=0.8,en;q=0.7")

	resp2, err := client.Do(req2)
	if err != nil {
		return nil, fmt.Errorf("ошибка отправки данных авторизации: %w", err)
	}
	body2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()

	sessionCookies, hasAuthCookie, hasRing := inspectSessionCookies(jar)
	finalURL := resp2.Request.URL.String()
	isLoggedIn := (hasAuthCookie || hasRing) && !strings.Contains(finalURL, "/sign")

	if isLoggedIn {
		sessionData := SessionData{Cookies: sessionCookies}
		data, err := json.MarshalIndent(sessionData, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("ошибка сериализации сессии Drom: %w", err)
		}
		if err := s.writeSessionAtomic(data); err != nil {
			return nil, fmt.Errorf("ошибка сохранения сессии Drom: %w", err)
		}

		return map[string]interface{}{
			"success": true,
			"message": "Успешная авторизация на Drom",
		}, nil
	}

	var bodyStr string
	if docReader, err := charset.NewReader(bytes.NewReader(body2), resp2.Header.Get("Content-Type")); err == nil {
		if decoded, err := io.ReadAll(docReader); err == nil {
			bodyStr = string(decoded)
		}
	}
	if bodyStr == "" {
		bodyStr = string(body2)
	}

	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(bodyStr))
	if doc != nil {
		if errMsg := strings.TrimSpace(doc.Find("#sign_errors, #password_errors, .formError.controlErrors").First().Text()); errMsg != "" {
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
		if doc.Find("input[name='code'], #code, .code-input").Length() > 0 ||
			strings.Contains(bodyStr, "подтвержд") ||
			strings.Contains(bodyStr, "код подтверждения") ||
			strings.Contains(bodyStr, "SMS") ||
			strings.Contains(bodyStr, "Telegram") {
			return map[string]interface{}{
				"success":   false,
				"need_code": true,
				"message":   "Требуется подтверждение входа (SMS или код из приложения)",
			}, nil
		}
	}

	return map[string]interface{}{
		"success": false,
		"error":   "Не удалось войти на Drom. Проверьте правильность введенных данных или воспользуйтесь авторизацией по Cookie.",
	}, nil
}
