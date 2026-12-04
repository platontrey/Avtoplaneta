package drom

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	fhttp "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"

	"avtoplaneta/pkg/logger"
)

type pendingLogin struct {
	Cookies      []SessionCookie   `json:"cookies"`
	ActionURL    string            `json:"action_url"`
	CodeField    string            `json:"code_field"`
	HiddenFields map[string]string `json:"hidden_fields"`
	Referer      string            `json:"referer"`
	ExpiresAt    time.Time         `json:"expires_at"`
}

func pendingLoginKey(cleanLogin string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(cleanLogin))))
	return pendingKeyPrefix + hex.EncodeToString(sum[:])
}

func (c *HTTPClient) savePendingLogin(ctx context.Context, cleanLogin string, pending pendingLogin) {
	key := pendingLoginKey(cleanLogin)
	if c.redis != nil {
		payload, err := json.Marshal(pending)
		if err == nil {
			if redisErr := c.redis.Set(ctx, key, payload, pendingLoginTTL).Err(); redisErr == nil {
				return
			} else {
				slog.WarnContext(ctx, "Failed to save pending Drom 2FA session in Redis, using in-memory fallback", logger.Err(redisErr))
			}
		} else {
			slog.WarnContext(ctx, "Failed to marshal pending Drom 2FA session", logger.Err(err))
		}
	}

	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	if c.pending == nil {
		c.pending = make(map[string]pendingLogin)
	}
	c.pending[key] = pending
}

func (c *HTTPClient) loadPendingLogin(ctx context.Context, cleanLogin string) (pendingLogin, bool) {
	key := pendingLoginKey(cleanLogin)
	if c.redis != nil {
		raw, err := c.redis.Get(ctx, key).Bytes()
		if err == nil {
			var pending pendingLogin
			if unmarshalErr := json.Unmarshal(raw, &pending); unmarshalErr == nil {
				if !time.Now().After(pending.ExpiresAt) {
					return pending, true
				}
			}
		}
	}

	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	if c.pending == nil {
		return pendingLogin{}, false
	}
	pending, ok := c.pending[key]
	if !ok {
		return pendingLogin{}, false
	}
	if time.Now().After(pending.ExpiresAt) {
		delete(c.pending, key)
		return pendingLogin{}, false
	}
	return pending, true
}

func (c *HTTPClient) deletePendingLogin(ctx context.Context, cleanLogin string) {
	key := pendingLoginKey(cleanLogin)
	if c.redis != nil {
		if err := c.redis.Del(ctx, key).Err(); err != nil {
			slog.WarnContext(ctx, "Failed to delete pending Drom 2FA session from Redis", logger.Err(err))
		}
	}

	c.pendingMu.Lock()
	if c.pending != nil {
		delete(c.pending, key)
	}
	c.pendingMu.Unlock()
}

// GetAuthStatus проверяет активность текущей сохранённой сессии Drom.
func (c *HTTPClient) GetAuthStatus(ctx context.Context) (map[string]interface{}, error) {
	session, err := c.store.Read()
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

	dialogsCount, verifyErr := c.verifyCookies(ctx, session.Cookies)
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

// SaveSession распознаёт cookie (cURL/JSON/Netscape/Header), проверяет их в Drom и сохраняет в файл.
func (c *HTTPClient) SaveSession(ctx context.Context, rawSession []byte) error {
	cookies := parseCookies(rawSession)
	if len(cookies) == 0 {
		return errors.New("не удалось распознать cookies в переданных данных (скопируйте строку с ring=... или json)")
	}

	dialogsCount, verifyErr := c.verifyCookies(ctx, cookies)
	if verifyErr != nil {
		return fmt.Errorf("Drom не принял переданные cookies (проверьте, что сессия активна и скопирован ключ ring): %w", verifyErr)
	}

	session := SessionData{Cookies: cookies}
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return err
	}

	if err := c.store.WriteAtomic(data); err != nil {
		return fmt.Errorf("ошибка записи %s: %w", c.store.path, err)
	}

	slog.InfoContext(ctx, "Drom session successfully verified and saved", slog.Int("dialogs_count", dialogsCount))
	return nil
}

func setBrowserNavigationHeaders(req *fhttp.Request) {
	req.Header = fhttp.Header{
		"sec-ch-ua":                 {secChUA},
		"sec-ch-ua-mobile":          {"?0"},
		"sec-ch-ua-platform":        {`"Windows"`},
		"upgrade-insecure-requests": {"1"},
		"user-agent":                {UserAgent},
		"accept":                    {"text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7"},
		"sec-fetch-site":            {"none"},
		"sec-fetch-mode":            {"navigate"},
		"sec-fetch-user":            {"?1"},
		"sec-fetch-dest":            {"document"},
		"accept-encoding":           {"gzip, deflate, br, zstd"},
		"accept-language":           {"ru-RU,ru;q=0.9,en-US;q=0.8,en;q=0.7"},
		fhttp.HeaderOrderKey: {
			"sec-ch-ua",
			"sec-ch-ua-mobile",
			"sec-ch-ua-platform",
			"upgrade-insecure-requests",
			"user-agent",
			"accept",
			"sec-fetch-site",
			"sec-fetch-mode",
			"sec-fetch-user",
			"sec-fetch-dest",
			"accept-encoding",
			"accept-language",
		},
		fhttp.PHeaderOrderKey: {":method", ":authority", ":scheme", ":path"},
	}
}

func setBrowserFormHeaders(req *fhttp.Request, origin, referer string) {
	req.Header = fhttp.Header{
		"sec-ch-ua":                 {secChUA},
		"sec-ch-ua-mobile":          {"?0"},
		"sec-ch-ua-platform":        {`"Windows"`},
		"upgrade-insecure-requests": {"1"},
		"origin":                    {origin},
		"content-type":              {"application/x-www-form-urlencoded"},
		"user-agent":                {UserAgent},
		"accept":                    {"text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7"},
		"sec-fetch-site":            {"same-origin"},
		"sec-fetch-mode":            {"navigate"},
		"sec-fetch-user":            {"?1"},
		"sec-fetch-dest":            {"document"},
		"referer":                   {referer},
		"accept-encoding":           {"gzip, deflate, br, zstd"},
		"accept-language":           {"ru-RU,ru;q=0.9,en-US;q=0.8,en;q=0.7"},
		fhttp.HeaderOrderKey: {
			"content-length",
			"sec-ch-ua",
			"sec-ch-ua-mobile",
			"sec-ch-ua-platform",
			"upgrade-insecure-requests",
			"origin",
			"content-type",
			"user-agent",
			"accept",
			"sec-fetch-site",
			"sec-fetch-mode",
			"sec-fetch-user",
			"sec-fetch-dest",
			"referer",
			"accept-encoding",
			"accept-language",
			"cookie",
		},
		fhttp.PHeaderOrderKey: {":method", ":authority", ":scheme", ":path"},
	}
}

func postLoginForm(ctx context.Context, client tls_client.HttpClient, targetURL, origin, referer string, formData url.Values) (*fhttp.Response, []byte, error) {
	req, err := fhttp.NewRequestWithContext(ctx, fhttp.MethodPost, targetURL, strings.NewReader(encodeFormValuesCP1251(formData)))
	if err != nil {
		return nil, nil, err
	}
	setBrowserFormHeaders(req, origin, referer)

	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}

	body, readErr := readResponseBody(resp, maxBodyBytes)
	if readErr != nil {
		return nil, nil, readErr
	}
	return resp, body, nil
}

// Login выполняет вход в Drom по логину/паролю и при необходимости обрабатывает 2FA-код.
func (c *HTTPClient) Login(ctx context.Context, login, password, code string) (map[string]interface{}, error) {
	cleanLogin := normalizeLogin(login)
	trimmedCode := strings.TrimSpace(code)

	if trimmedCode != "" {
		return c.submitTwoFactorCode(ctx, cleanLogin, trimmedCode)
	}

	c.deletePendingLogin(ctx, cleanLogin)

	jar := tls_client.NewCookieJar()
	client, err := c.newTLSClient(jar, 20*time.Second)
	if err != nil {
		return nil, fmt.Errorf("init tls client: %w", err)
	}
	defer client.Close()

	signURL := c.dromURL(signPath)
	req1, err := fhttp.NewRequestWithContext(ctx, fhttp.MethodGet, signURL, nil)
	if err != nil {
		return nil, err
	}
	setBrowserNavigationHeaders(req1)

	resp1, err := client.Do(req1)
	if err != nil {
		return nil, fmt.Errorf("ошибка запроса страницы входа: %w", err)
	}
	body1, readErr1 := readResponseBody(resp1, maxBodyBytes)
	if readErr1 != nil {
		return nil, fmt.Errorf("ошибка чтения страницы входа: %w", readErr1)
	}

	body1Str := decodeBody(body1, resp1.Header.Get("Content-Type"))
	doc1, _ := goquery.NewDocumentFromReader(strings.NewReader(body1Str))

	if isCaptchaChallenge(resp1, body1Str, doc1) {
		finalSignURL := signURL
		if resp1.Request != nil && resp1.Request.URL != nil {
			finalSignURL = resp1.Request.URL.String()
		}
		slog.WarnContext(ctx, "Drom login GET redirected to captcha challenge", slog.String("url", finalSignURL))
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
	formData.Set("password", password)

	loginPostURL := c.dromURL(loginPostPath)
	resp2, body2, err := postLoginForm(ctx, client, loginPostURL, c.dromURL(""), signURL, formData)
	if err != nil {
		return nil, fmt.Errorf("ошибка отправки данных авторизации: %w", err)
	}

	return c.finalizeLoginResponse(ctx, cleanLogin, jar, resp2, body2)
}

func (c *HTTPClient) submitTwoFactorCode(ctx context.Context, cleanLogin, code string) (map[string]interface{}, error) {
	pending, ok := c.loadPendingLogin(ctx, cleanLogin)
	if !ok {
		return map[string]interface{}{
			"success": false,
			"error":   "Сессия подтверждения истекла. Нажмите «Войти в Drom» ещё раз для получения нового кода.",
		}, nil
	}

	jar := tls_client.NewCookieJar()
	fhttpCookies := make([]*fhttp.Cookie, 0, len(pending.Cookies))
	for _, sc := range pending.Cookies {
		fhttpCookies = append(fhttpCookies, &fhttp.Cookie{
			Name:  sc.Name,
			Value: sc.Value,
		})
	}
	for _, target := range []string{pending.ActionURL, c.dromURL("")} {
		if strings.TrimSpace(target) == "" {
			continue
		}
		if parsedURL, parseErr := url.Parse(target); parseErr == nil && parsedURL.Scheme != "" && parsedURL.Host != "" {
			jar.SetCookies(parsedURL, fhttpCookies)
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
		actionURL = c.dromURL(loginPostPath)
	}

	origin := c.dromURL("")
	if parsedAction, parseErr := url.Parse(actionURL); parseErr == nil && parsedAction.Scheme != "" && parsedAction.Host != "" {
		origin = parsedAction.Scheme + "://" + parsedAction.Host
	}
	referer := pending.Referer
	if referer == "" {
		referer = actionURL
	}

	client, err := c.newTLSClient(jar, 20*time.Second)
	if err != nil {
		return nil, fmt.Errorf("init 2FA tls client: %w", err)
	}
	defer client.Close()

	resp, body, err := postLoginForm(ctx, client, actionURL, origin, referer, formData)
	if err != nil {
		return nil, fmt.Errorf("ошибка отправки кода подтверждения: %w", err)
	}

	return c.finalizeLoginResponse(ctx, cleanLogin, jar, resp, body)
}

func (c *HTTPClient) finalizeLoginResponse(ctx context.Context, cleanLogin string, jar fhttp.CookieJar, resp *fhttp.Response, body []byte) (map[string]interface{}, error) {
	bodyStr := decodeBody(body, resp.Header.Get("Content-Type"))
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

	if isCaptchaChallenge(resp, bodyStr, doc) {
		slog.WarnContext(ctx, "Drom login POST triggered captcha challenge", slog.String("final_url", finalURL))
		return map[string]interface{}{
			"success":          false,
			"captcha_required": true,
			"error":            "Drom заблокировал вход проверкой от ботов (reCAPTCHA). Пожалуйста, используйте вкладку «Вставка Cookie».",
		}, nil
	}

	sessionCookies, hasAuthCookie, _ := inspectSessionCookiesForURL(jar, finalURL, c.dromURL(""))
	if hasAuthCookie && !strings.Contains(finalPath, "/sign") && !strings.Contains(finalPath, "/verify") {
		dialogsCount, verifyErr := c.verifyCookies(ctx, sessionCookies)
		if verifyErr == nil {
			sessionData := SessionData{Cookies: sessionCookies}
			data, marshalErr := json.MarshalIndent(sessionData, "", "  ")
			if marshalErr != nil {
				return nil, fmt.Errorf("ошибка сериализации сессии Drom: %w", marshalErr)
			}
			if writeErr := c.store.WriteAtomic(data); writeErr != nil {
				return nil, fmt.Errorf("ошибка сохранения сессии Drom: %w", writeErr)
			}
			c.deletePendingLogin(ctx, cleanLogin)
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
	if challenge, ok := extractCodeForm(reqURL, doc, bodyStr); ok {
		c.savePendingLogin(ctx, cleanLogin, pendingLogin{
			Cookies:      sessionCookies,
			ActionURL:    challenge.ActionURL,
			CodeField:    challenge.CodeField,
			HiddenFields: challenge.HiddenFields,
			Referer:      finalURL,
			ExpiresAt:    time.Now().Add(pendingLoginTTL),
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
