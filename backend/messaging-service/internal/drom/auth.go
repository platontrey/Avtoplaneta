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

const (
	pendingStepCode  = "code"
	pendingStepPhone = "phone"
	maxAuto2FASteps  = 2
)

type pendingLogin struct {
	Step         string            `json:"step,omitempty"`
	Method       string            `json:"method,omitempty"`
	Cookies      []SessionCookie   `json:"cookies"`
	ActionURL    string            `json:"action_url"`
	CodeField    string            `json:"code_field"`
	PhoneField   string            `json:"phone_field,omitempty"`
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

// Logout удаляет сохранённую сессию Drom и очищает незавершённые попытки 2FA в памяти.
func (c *HTTPClient) Logout(ctx context.Context) error {
	if err := c.store.Delete(); err != nil {
		return err
	}
	c.pendingMu.Lock()
	c.pending = make(map[string]pendingLogin)
	c.pendingMu.Unlock()

	slog.InfoContext(ctx, "Drom session cleared (logged out)")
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

func submitFormWithMethod(ctx context.Context, client tls_client.HttpClient, method, targetURL, origin, referer string, formData url.Values) (*fhttp.Response, []byte, error) {
	if !strings.EqualFold(method, fhttp.MethodGet) {
		return postLoginForm(ctx, client, targetURL, origin, referer, formData)
	}

	parsedURL, err := url.Parse(targetURL)
	if err != nil {
		return nil, nil, err
	}
	query := parsedURL.Query()
	for k, vals := range formData {
		query.Del(k)
		for _, v := range vals {
			query.Add(k, v)
		}
	}
	parsedURL.RawQuery = query.Encode()

	req, err := fhttp.NewRequestWithContext(ctx, fhttp.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	setBrowserNavigationHeaders(req)
	if referer != "" {
		req.Header.Set("referer", referer)
		req.Header.Set("sec-fetch-site", "same-origin")
	}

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

func (c *HTTPClient) fetchSignPage(ctx context.Context, client tls_client.HttpClient) (string, string, map[string]interface{}, error) {
	signURL := c.dromURL(signPath)
	req, err := fhttp.NewRequestWithContext(ctx, fhttp.MethodGet, signURL, nil)
	if err != nil {
		return "", signURL, nil, err
	}
	setBrowserNavigationHeaders(req)

	resp, err := client.Do(req)
	if err != nil {
		return "", signURL, nil, fmt.Errorf("ошибка запроса страницы входа: %w", err)
	}
	body, readErr := readResponseBody(resp, maxBodyBytes)
	if readErr != nil {
		return "", signURL, nil, fmt.Errorf("ошибка чтения страницы входа: %w", readErr)
	}

	bodyStr := decodeBody(body, resp.Header.Get("Content-Type"))
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(bodyStr))

	if isCaptchaChallenge(resp, bodyStr, doc) {
		finalSignURL := signURL
		if resp.Request != nil && resp.Request.URL != nil {
			finalSignURL = resp.Request.URL.String()
		}
		slog.WarnContext(ctx, "Drom login GET redirected to captcha challenge", slog.String("url", finalSignURL))
		return "", signURL, map[string]interface{}{
			"success":          false,
			"captcha_required": true,
			"error":            "Drom заблокировал страницу входа проверкой от ботов (reCAPTCHA). Автоматический вход по логину/паролю заблокирован сервером Drom. Пожалуйста, используйте вкладку «Вставка Cookie» — это занимает 30 секунд и надёжно работает.",
		}, nil
	}

	csrfToken := extractCSRFTokenFromBody(body, doc)
	if csrfToken == "" {
		return "", signURL, map[string]interface{}{
			"success": false,
			"error":   "Не удалось получить CSRF токен со страницы входа Drom (страница защищена капчей). Воспользуйтесь вкладкой «Вставка Cookie».",
		}, nil
	}

	return csrfToken, signURL, nil, nil
}

func (c *HTTPClient) resolvePhoneLoginPostURL(ctx context.Context, client tls_client.HttpClient, signURL, cleanPhone string) string {
	params := url.Values{}
	params.Set("text", cleanPhone)
	params.Set("mode", "reg")
	params.Set("showSource", "1")
	params.Set("dromOnly", "1")
	params.Set("allowQuickRestoreLinks", "0")
	helperURL := c.dromURL(signRecoverHelperPath) + "?" + params.Encode()

	req, err := fhttp.NewRequestWithContext(ctx, fhttp.MethodGet, helperURL, nil)
	if err != nil {
		return c.dromURL(phoneLoginPostPath)
	}
	setBrowserAjaxHeaders(req, "", signURL, "")

	resp, err := client.Do(req)
	if err != nil {
		return c.dromURL(phoneLoginPostPath)
	}
	_, _ = readResponseBody(resp, maxBodyBytes)
	return c.dromURL(phoneLoginPostPath)
}

func (c *HTTPClient) buildJarFromPending(pending pendingLogin) fhttp.CookieJar {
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
	return jar
}

// Login выполняет вход в Drom (по паролю или по номеру телефона) и обрабатывает пошаговое 2FA-подтверждение.
func (c *HTTPClient) Login(ctx context.Context, req LoginRequest) (map[string]interface{}, error) {
	cleanLogin := normalizeLogin(req.Login)
	cleanPhone := normalizeLogin(req.Phone)
	if cleanLogin == "" && cleanPhone != "" {
		cleanLogin = cleanPhone
	}
	trimmedCode := strings.TrimSpace(req.Code)

	knownPhone := cleanPhone
	if knownPhone == "" && IsPhoneLogin(cleanLogin) {
		knownPhone = cleanLogin
	}

	if trimmedCode != "" {
		return c.submitTwoFactorCode(ctx, cleanLogin, trimmedCode, knownPhone)
	}

	if cleanPhone != "" {
		if pending, ok := c.loadPendingLogin(ctx, cleanLogin); ok && pending.Step == pendingStepPhone {
			return c.submitTwoFactorPhone(ctx, cleanLogin, cleanPhone)
		}
	}

	c.deletePendingLogin(ctx, cleanLogin)

	jar := tls_client.NewCookieJar()
	client, err := c.newTLSClient(jar, 20*time.Second)
	if err != nil {
		return nil, fmt.Errorf("init tls client: %w", err)
	}
	defer client.Close()

	csrfToken, signURL, earlyResp, err := c.fetchSignPage(ctx, client)
	if err != nil {
		return nil, err
	}
	if earlyResp != nil {
		return earlyResp, nil
	}

	formData := url.Values{}
	formData.Set("csrfToken", csrfToken)
	formData.Set("sign", cleanLogin)

	var postURL string
	if req.Password == "" {
		if !IsPhoneLogin(cleanLogin) {
			return map[string]interface{}{
				"success": false,
				"error":   "Для входа без пароля укажите корректный номер телефона",
			}, nil
		}
		formData.Set("radio", "reg")
		postURL = c.resolvePhoneLoginPostURL(ctx, client, signURL, cleanLogin)
	} else {
		formData.Set("radio", "sign")
		formData.Set("password", req.Password)
		postURL = c.dromURL(loginPostPath)
	}

	resp, body, err := postLoginForm(ctx, client, postURL, c.dromURL(""), signURL, formData)
	if err != nil {
		return nil, fmt.Errorf("ошибка отправки данных авторизации: %w", err)
	}

	return c.finalizeLoginResponse(ctx, client, cleanLogin, jar, resp, body, knownPhone, 0)
}

func (c *HTTPClient) submitPendingChallenge(ctx context.Context, cleanLogin string, pending pendingLogin, fieldName, fieldValue, errPrefix, knownPhone string) (map[string]interface{}, error) {
	jar := c.buildJarFromPending(pending)

	formData := url.Values{}
	for k, v := range pending.HiddenFields {
		formData.Set(k, v)
	}
	if fieldName != "" {
		formData.Set(fieldName, fieldValue)
	}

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

	resp, body, err := submitFormWithMethod(ctx, client, pending.Method, actionURL, origin, referer, formData)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errPrefix, err)
	}

	return c.finalizeLoginResponse(ctx, client, cleanLogin, jar, resp, body, knownPhone, 0)
}

func (c *HTTPClient) submitTwoFactorCode(ctx context.Context, cleanLogin, code, knownPhone string) (map[string]interface{}, error) {
	pending, ok := c.loadPendingLogin(ctx, cleanLogin)
	if !ok {
		return map[string]interface{}{
			"success": false,
			"error":   "Сессия подтверждения истекла. Нажмите «Войти в Drom» ещё раз для получения нового кода.",
		}, nil
	}

	if pending.Step == pendingStepPhone {
		return map[string]interface{}{
			"success":    false,
			"need_phone": true,
			"error":      "Сначала укажите номер телефона для получения кода подтверждения.",
		}, nil
	}

	codeField := pending.CodeField
	if codeField == "" {
		codeField = "code"
	}
	return c.submitPendingChallenge(ctx, cleanLogin, pending, codeField, code, "ошибка отправки кода подтверждения", knownPhone)
}

func (c *HTTPClient) submitTwoFactorPhone(ctx context.Context, cleanLogin, phone string) (map[string]interface{}, error) {
	if !IsPhoneLogin(phone) {
		return map[string]interface{}{
			"success":    false,
			"need_phone": true,
			"error":      "Укажите корректный номер телефона для подтверждения входа",
		}, nil
	}

	pending, ok := c.loadPendingLogin(ctx, cleanLogin)
	if !ok {
		return map[string]interface{}{
			"success": false,
			"error":   "Сессия подтверждения истекла. Нажмите «Войти в Drom» ещё раз.",
		}, nil
	}

	phoneField := pending.PhoneField
	if phoneField == "" {
		phoneField = "phone"
	}
	return c.submitPendingChallenge(ctx, cleanLogin, pending, phoneField, phone, "ошибка отправки номера телефона для 2FA", phone)
}

func (c *HTTPClient) finalizeLoginResponse(ctx context.Context, client tls_client.HttpClient, cleanLogin string, jar fhttp.CookieJar, resp *fhttp.Response, body []byte, knownPhone string, depth int) (map[string]interface{}, error) {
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
		if errMsg := strings.TrimSpace(doc.Find("#sign_errors, #password_errors, #code_errors, .formError.controlErrors, .errorsContainer").First().Text()); errMsg != "" {
			return map[string]interface{}{
				"success": false,
				"error":   errMsg,
			}, nil
		}
	}

	var reqURL *url.URL
	if resp.Request != nil {
		reqURL = resp.Request.URL
	}
	if challenge, ok := extractCodeForm(reqURL, doc, bodyStr); ok {
		c.savePendingLogin(ctx, cleanLogin, pendingLogin{
			Step:         pendingStepCode,
			Method:       challenge.Method,
			Cookies:      sessionCookies,
			ActionURL:    challenge.ActionURL,
			CodeField:    challenge.CodeField,
			HiddenFields: challenge.HiddenFields,
			Referer:      finalURL,
			ExpiresAt:    time.Now().Add(pendingLoginTTL),
		})
		msg := "Требуется подтверждение входа (введите код из SMS, звонка или приложения Drom)"
		if doc != nil {
			if banner := strings.Join(strings.Fields(doc.Find(".sign-form-banner").First().Text()), " "); banner != "" {
				msg = banner
			} else if title := strings.Join(strings.Fields(doc.Find(".sign-form__title").First().Text()), " "); title != "" {
				msg = title
			}
		}
		return map[string]interface{}{
			"success":   false,
			"need_code": true,
			"message":   msg,
		}, nil
	}

	if phoneChallenge, ok := extractPhoneChallengeForm(reqURL, doc, bodyStr); ok {
		canAutoSubmit := (!phoneChallenge.NeedsPhoneInput || knownPhone != "") && depth < maxAuto2FASteps
		if canAutoSubmit {
			formData := url.Values{}
			for k, v := range phoneChallenge.HiddenFields {
				formData.Set(k, v)
			}
			if phoneChallenge.NeedsPhoneInput && phoneChallenge.PhoneField != "" {
				formData.Set(phoneChallenge.PhoneField, knownPhone)
			}

			actionURL := phoneChallenge.ActionURL
			if actionURL == "" {
				actionURL = finalURL
			}
			if actionURL == "" {
				actionURL = c.dromURL(loginPostPath)
			}
			origin := c.dromURL("")
			if parsedAction, parseErr := url.Parse(actionURL); parseErr == nil && parsedAction.Scheme != "" && parsedAction.Host != "" {
				origin = parsedAction.Scheme + "://" + parsedAction.Host
			}
			referer := finalURL
			if referer == "" {
				referer = actionURL
			}

			nextResp, nextBody, postErr := submitFormWithMethod(ctx, client, phoneChallenge.Method, actionURL, origin, referer, formData)
			if postErr != nil {
				return nil, fmt.Errorf("ошибка отправки шага подтверждения по телефону: %w", postErr)
			}
			return c.finalizeLoginResponse(ctx, client, cleanLogin, jar, nextResp, nextBody, knownPhone, depth+1)
		}

		c.savePendingLogin(ctx, cleanLogin, pendingLogin{
			Step:         pendingStepPhone,
			Method:       phoneChallenge.Method,
			Cookies:      sessionCookies,
			ActionURL:    phoneChallenge.ActionURL,
			PhoneField:   phoneChallenge.PhoneField,
			HiddenFields: phoneChallenge.HiddenFields,
			Referer:      finalURL,
			ExpiresAt:    time.Now().Add(pendingLoginTTL),
		})
		return map[string]interface{}{
			"success":    false,
			"need_phone": true,
			"message":    "Требуется указать номер телефона для прохождения 2FA на Drom",
		}, nil
	}

	if fallbackURL, ok := extractSMSFallbackLink(reqURL, doc); ok && depth < maxAuto2FASteps {
		nextReq, reqErr := fhttp.NewRequestWithContext(ctx, fhttp.MethodGet, fallbackURL, nil)
		if reqErr == nil {
			setBrowserNavigationHeaders(nextReq)
			if finalURL != "" {
				nextReq.Header.Set("referer", finalURL)
				nextReq.Header.Set("sec-fetch-site", "same-origin")
			}
			nextResp, doErr := client.Do(nextReq)
			if doErr == nil {
				nextBody, readErr := readResponseBody(nextResp, maxBodyBytes)
				if readErr == nil {
					return c.finalizeLoginResponse(ctx, client, cleanLogin, jar, nextResp, nextBody, knownPhone, depth+1)
				}
			}
		}
	}

	if doc != nil {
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

	title, actions, inputs, buttons, links, snippet := describeAuthHTML(doc)
	slog.WarnContext(ctx, "Drom login response did not match auth/2FA/error patterns",
		slog.Int("status", resp.StatusCode),
		slog.String("final_url", finalURL),
		slog.String("title", title),
		slog.Any("form_actions", actions),
		slog.Any("form_inputs", inputs),
		slog.Any("form_buttons", buttons),
		slog.Any("links", links),
		slog.String("text_snippet", snippet),
	)

	return map[string]interface{}{
		"success": false,
		"error":   "Не удалось войти на Drom. Проверьте правильность введённых данных или воспользуйтесь авторизацией по Cookie.",
	}, nil
}
