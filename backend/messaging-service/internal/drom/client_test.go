package drom

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/charmap"
	fhttp "github.com/bogdanfinn/fhttp"
)

func newTestClient(t *testing.T, baseURL string, existingSession string) (*HTTPClient, string) {
	t.Helper()
	target := filepath.Join(t.TempDir(), "drom_session.json")
	if existingSession != "" {
		require.NoError(t, os.WriteFile(target, []byte(existingSession), 0600))
	}
	client := NewClient(nil, target)
	client.baseURL = baseURL
	return client, target
}

func TestValidateHTTPResponse_RejectsLoginAndCaptcha(t *testing.T) {
	u, _ := url.Parse("https://my.drom.ru/sign")
	err := validateHTTPResponse(&fhttp.Response{Request: &fhttp.Request{URL: u}}, []byte(`{}`))
	require.Error(t, err)

	err = validateHTTPResponse(nil, []byte(`<!DOCTYPE html><html><body>Login</body></html>`))
	require.Error(t, err)

	err = validateHTTPResponse(nil, []byte(`<form action="/sign"><input name="csrfToken" value="x"></form>`))
	require.Error(t, err)

	err = validateHTTPResponse(nil, []byte(`{"briefs":[]}`))
	require.NoError(t, err)
}

func TestSessionStore_WriteAtomic(t *testing.T) {
	target := filepath.Join(t.TempDir(), "drom_session.json")
	store := newSessionStore(target)

	payload := []byte(`{"cookies":[{"name":"ring","value":"abc"}]}`)
	require.NoError(t, store.WriteAtomic(payload))

	readBack, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, payload, readBack)

	session, err := store.Read()
	require.NoError(t, err)
	require.Len(t, session.Cookies, 1)
	require.Equal(t, "ring", session.Cookies[0].Name)
}

func TestLogin_PostRedirectToVerify_ReturnsCaptchaWithoutOverwritingSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "ring_session", Value: "anon-sess", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="tok123"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			http.Redirect(w, r, "/verify", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/verify":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/verify"><input type="hidden" name="g-recaptcha-response" value=""/><button id="send-button">OK</button></form>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	initial := `{"cookies":[{"name":"uid","value":"existing-valid"}]}`
	client, sessionPath := newTestClient(t, srv.URL, initial)

	res, err := client.Login(context.Background(), LoginRequest{Login: "avto-planeta", Password: "secret"})
	require.NoError(t, err)
	require.Equal(t, false, res["success"])
	require.Equal(t, true, res["captcha_required"])

	after, readErr := os.ReadFile(sessionPath)
	require.NoError(t, readErr)
	require.Equal(t, initial, string(after))
}

func TestLogin_SuccessAndVerified(t *testing.T) {
	var receivedLogin string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="tok123"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			require.NoError(t, r.ParseForm())
			receivedLogin = r.FormValue("sign")
			require.Equal(t, "tok123", r.FormValue("csrfToken"))
			require.Equal(t, "secret", r.FormValue("password"))
			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "998877", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "login", Value: "avto-planeta", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body>Личный кабинет</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			c, err := r.Cookie("uid")
			require.NoError(t, err)
			require.Equal(t, "998877", c.Value)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"briefs":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := newTestClient(t, srv.URL, "")
	res, err := client.Login(context.Background(), LoginRequest{Login: "avto-planeta", Password: "secret"})
	require.NoError(t, err)
	require.Equal(t, true, res["success"])
	require.Equal(t, "avto-planeta", receivedLogin)

	saved, err := client.store.Read()
	require.NoError(t, err)
	var names []string
	for _, c := range saved.Cookies {
		names = append(names, c.Name)
	}
	require.Contains(t, names, "uid")
	require.Contains(t, names, "login")
}

func TestLogin_CyrillicAndExactFormContract(t *testing.T) {
	var rawBody string
	var rawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=windows-1251")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="tok_cp1251"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			rawQuery = r.URL.RawQuery
			bodyBytes, readErr := io.ReadAll(r.Body)
			require.NoError(t, readErr)
			rawBody = string(bodyBytes)

			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "555", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			_, _ = w.Write([]byte(`<html><body>OK</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"briefs":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := newTestClient(t, srv.URL, "")
	res, err := client.Login(context.Background(), LoginRequest{Login: "Автопланета", Password: " Пароль 123 "})
	require.NoError(t, err)
	require.Equal(t, true, res["success"])

	require.Equal(t, "login_by_password=1", rawQuery)
	require.NotContains(t, rawBody, "login_by_password=")

	parsed, parseErr := url.ParseQuery(rawBody)
	require.NoError(t, parseErr)

	decodedSign, decSignErr := charmap.Windows1251.NewDecoder().String(parsed.Get("sign"))
	require.NoError(t, decSignErr)
	require.Equal(t, "Автопланета", decodedSign)

	decodedPass, decPassErr := charmap.Windows1251.NewDecoder().String(parsed.Get("password"))
	require.NoError(t, decPassErr)
	require.Equal(t, " Пароль 123 ", decodedPass)
}

func TestLogin_AuthCookieButVerificationFails_DoesNotOverwriteSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="tok123"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "stale-uid", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			_, _ = w.Write([]byte(`<html><body>OK</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>Please login</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	initial := `{"cookies":[{"name":"uid","value":"existing-valid"}]}`
	client, sessionPath := newTestClient(t, srv.URL, initial)

	res, err := client.Login(context.Background(), LoginRequest{Login: "avto-planeta", Password: "secret"})
	require.NoError(t, err)
	require.Equal(t, false, res["success"])

	after, readErr := os.ReadFile(sessionPath)
	require.NoError(t, readErr)
	require.Equal(t, initial, string(after))
}

func TestLogin_TwoFactorFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="csrf1"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "twofa_cookie", Value: "pending-999", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign/confirm">
				<input type="hidden" name="csrfToken" value="csrf2"/>
				<input type="hidden" name="stepToken" value="step-xyz"/>
				<input type="text" name="code"/>
			</form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign/confirm":
			c, err := r.Cookie("twofa_cookie")
			require.NoError(t, err)
			require.Equal(t, "pending-999", c.Value)
			require.NoError(t, r.ParseForm())
			require.Equal(t, "csrf2", r.FormValue("csrfToken"))
			require.Equal(t, "step-xyz", r.FormValue("stepToken"))
			require.Equal(t, "123456", r.FormValue("code"))

			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "777", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			_, _ = w.Write([]byte(`<html><body>OK</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			c, err := r.Cookie("uid")
			require.NoError(t, err)
			require.Equal(t, "777", c.Value)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"briefs":[{"dialogId":1,"interlocutor":"Ivan"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := newTestClient(t, srv.URL, "")

	res1, err := client.Login(context.Background(), LoginRequest{Login: "+7 (999) 111-22-33", Password: "secret"})
	require.NoError(t, err)
	require.Equal(t, false, res1["success"])
	require.Equal(t, true, res1["need_code"])

	res2, err := client.Login(context.Background(), LoginRequest{Login: "+7 (999) 111-22-33", Password: "secret", Code: "123456"})
	require.NoError(t, err)
	require.Equal(t, true, res2["success"])

	saved, err := client.store.Read()
	require.NoError(t, err)
	require.NotEmpty(t, saved.Cookies)
}

func TestLogin_ExpiredTwoFactorSession(t *testing.T) {
	client, _ := newTestClient(t, "http://127.0.0.1:1", "")
	res, err := client.Login(context.Background(), LoginRequest{Login: "+79991112233", Password: "secret", Code: "123456"})
	require.NoError(t, err)
	require.Equal(t, false, res["success"])
	msg, ok := res["error"].(string)
	require.True(t, ok)
	require.True(t, strings.Contains(msg, "истекла"))
}

func TestSaveSession_DoesNotOverwriteOnInvalidCookies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>Login required</body></html>`))
	}))
	defer srv.Close()

	initial := `{"cookies":[{"name":"uid","value":"existing-valid"}]}`
	client, sessionPath := newTestClient(t, srv.URL, initial)

	err := client.SaveSession(context.Background(), []byte("ring=bad-token; ring_session=bad"))
	require.Error(t, err)

	after, readErr := os.ReadFile(sessionPath)
	require.NoError(t, readErr)
	require.Equal(t, initial, string(after))
}

func TestLogin_GzipDecompressionAndBrowserHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, UserAgent, r.Header.Get("User-Agent"))
		require.Contains(t, r.Header.Get("Sec-Ch-Ua"), "Chromium")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			_, _ = gz.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="gz-tok"/></form>`))
			require.NoError(t, gz.Close())
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			require.NoError(t, r.ParseForm())
			require.Equal(t, "gz-tok", r.FormValue("csrfToken"))
			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "321", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			_, _ = w.Write([]byte(`<html><body>OK</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			_, _ = gz.Write([]byte(`{"briefs":[{"dialogId":7,"interlocutor":"Alex"}]}`))
			require.NoError(t, gz.Close())
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := newTestClient(t, srv.URL, "")
	res, err := client.Login(context.Background(), LoginRequest{Login: "avto-planeta", Password: "secret"})
	require.NoError(t, err)
	require.Equal(t, true, res["success"])
}

func TestLogin_PasswordlessPhoneSMSFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="phone-csrf"/></form>`))
		case r.Method == http.MethodGet && r.URL.Path == "/sign/recover/helper":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<div class="infoExists">Аккаунт найден</div>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			require.Equal(t, "1", r.URL.Query().Get("canRecall"))
			require.NoError(t, r.ParseForm())
			require.Equal(t, "phone-csrf", r.FormValue("csrfToken"))
			require.Equal(t, "reg", r.FormValue("radio"))
			require.Equal(t, "+79991112233", r.FormValue("sign"))
			require.False(t, r.Form.Has("password"))

			http.SetCookie(w, &http.Cookie{Name: "sms_pending", Value: "p-123", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign/confirm">
				<input type="hidden" name="csrfToken" value="sms-csrf-2"/>
				<p>Введите последние 4 цифры входящего номера</p>
				<input type="tel" name="pin"/>
			</form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign/confirm":
			c, err := r.Cookie("sms_pending")
			require.NoError(t, err)
			require.Equal(t, "p-123", c.Value)
			require.NoError(t, r.ParseForm())
			require.Equal(t, "sms-csrf-2", r.FormValue("csrfToken"))
			require.Equal(t, "4321", r.FormValue("pin"))

			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "888", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			_, _ = w.Write([]byte(`<html><body>OK</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			c, err := r.Cookie("uid")
			require.NoError(t, err)
			require.Equal(t, "888", c.Value)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"briefs":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := newTestClient(t, srv.URL, "")

	res1, err := client.Login(context.Background(), LoginRequest{Login: "+7 (999) 111-22-33"})
	require.NoError(t, err)
	require.Equal(t, false, res1["success"])
	require.Equal(t, true, res1["need_code"])

	res2, err := client.Login(context.Background(), LoginRequest{Login: "+7 (999) 111-22-33", Code: "4321"})
	require.NoError(t, err)
	require.Equal(t, true, res2["success"])

	saved, err := client.store.Read()
	require.NoError(t, err)
	require.NotEmpty(t, saved.Cookies)
}

func TestLogin_TwoFactorPhoneStep_UsernameNeedsPhone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="tok1"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "twofa_step", Value: "need-phone", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign/phone">
				<input type="hidden" name="csrfToken" value="tok2"/>
				<p>Подтвердите номер телефона для получения кода</p>
				<input type="tel" name="phoneNumber"/>
			</form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign/phone":
			c, err := r.Cookie("twofa_step")
			require.NoError(t, err)
			require.Equal(t, "need-phone", c.Value)
			require.NoError(t, r.ParseForm())
			require.Equal(t, "tok2", r.FormValue("csrfToken"))
			require.Equal(t, "+79995556677", r.FormValue("phoneNumber"))

			http.SetCookie(w, &http.Cookie{Name: "twofa_step", Value: "need-code", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign/confirm">
				<input type="hidden" name="csrfToken" value="tok3"/>
				<input type="text" name="smsCode"/>
			</form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign/confirm":
			c, err := r.Cookie("twofa_step")
			require.NoError(t, err)
			require.Equal(t, "need-code", c.Value)
			require.NoError(t, r.ParseForm())
			require.Equal(t, "tok3", r.FormValue("csrfToken"))
			require.Equal(t, "9876", r.FormValue("smsCode"))

			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "444", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			_, _ = w.Write([]byte(`<html><body>OK</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			c, err := r.Cookie("uid")
			require.NoError(t, err)
			require.Equal(t, "444", c.Value)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"briefs":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := newTestClient(t, srv.URL, "")

	res1, err := client.Login(context.Background(), LoginRequest{Login: "avto-planeta", Password: "secret"})
	require.NoError(t, err)
	require.Equal(t, false, res1["success"])
	require.Equal(t, true, res1["need_phone"])

	res2, err := client.Login(context.Background(), LoginRequest{
		Login:    "avto-planeta",
		Password: "secret",
		Phone:    "+7 (999) 555-66-77",
	})
	require.NoError(t, err)
	require.Equal(t, false, res2["success"])
	require.Equal(t, true, res2["need_code"])

	res3, err := client.Login(context.Background(), LoginRequest{Login: "avto-planeta", Code: "9876"})
	require.NoError(t, err)
	require.Equal(t, true, res3["success"])
}

func TestLogin_TwoFactorPhoneStep_AutoSubmitsWhenLoginIsPhone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="tok1"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "twofa_flow", Value: "choose-method", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign/method">
				<input type="hidden" name="csrfToken" value="tok2"/>
				<label><input type="radio" name="channel" value="telegram" checked/> Telegram</label>
				<label><input type="radio" name="channel" value="sms"/> SMS на телефон</label>
				<button type="submit">Получить код</button>
			</form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign/method":
			require.NoError(t, r.ParseForm())
			require.Equal(t, "sms", r.FormValue("channel"))
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign/phone-confirm">
				<input type="hidden" name="csrfToken" value="tok3"/>
				<input type="tel" name="phone"/>
			</form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign/phone-confirm":
			require.NoError(t, r.ParseForm())
			require.Equal(t, "+79995556677", r.FormValue("phone"))
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign/confirm">
				<input type="hidden" name="csrfToken" value="tok4"/>
				<input type="text" name="code"/>
			</form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign/confirm":
			require.NoError(t, r.ParseForm())
			require.Equal(t, "5544", r.FormValue("code"))
			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "666", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			_, _ = w.Write([]byte(`<html><body>OK</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"briefs":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := newTestClient(t, srv.URL, "")

	res1, err := client.Login(context.Background(), LoginRequest{Login: "+7 (999) 555-66-77", Password: "secret"})
	require.NoError(t, err)
	require.Equal(t, false, res1["success"])
	require.Equal(t, true, res1["need_code"])

	res2, err := client.Login(context.Background(), LoginRequest{Login: "+79995556677", Code: "5544"})
	require.NoError(t, err)
	require.Equal(t, true, res2["success"])
}

func TestLogin_SMSFallbackLinkAndApproveCodeWithBanner(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="tok1"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<div class="sign-form__title">Подтвердите вход</div>
				<div class="sign-sms-fallback"><a href="/sign/sms-fallback?t=1">Получить код по СМС</a></div>`))
		case r.Method == http.MethodGet && r.URL.Path == "/sign/sms-fallback":
			require.Equal(t, "1", r.URL.Query().Get("t"))
			http.SetCookie(w, &http.Cookie{Name: "sms_tok", Value: "sms-1", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<div class="sign-form-banner">Мы отправили СМС с кодом</div>
				<form method="POST" action="/sign/approve">
					<input type="hidden" name="csrfToken" value="tok2"/>
					<input type="text" name="approveCode" inputmode="numeric"/>
				</form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign/approve":
			c, err := r.Cookie("sms_tok")
			require.NoError(t, err)
			require.Equal(t, "sms-1", c.Value)
			require.NoError(t, r.ParseForm())
			require.Equal(t, "7788", r.FormValue("approveCode"))
			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "999", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			_, _ = w.Write([]byte(`<html><body>OK</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"briefs":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := newTestClient(t, srv.URL, "")

	res1, err := client.Login(context.Background(), LoginRequest{Login: "avto-planeta", Password: "secret"})
	require.NoError(t, err)
	require.Equal(t, false, res1["success"])
	require.Equal(t, true, res1["need_code"])
	require.Equal(t, "Мы отправили СМС с кодом", res1["message"])

	res2, err := client.Login(context.Background(), LoginRequest{Login: "avto-planeta", Code: "7788"})
	require.NoError(t, err)
	require.Equal(t, true, res2["success"])
}

func TestLogout_RemovesSessionFileAndResetsStatus(t *testing.T) {
	initial := `{"cookies":[{"name":"uid","value":"existing-valid"}]}`
	client, sessionPath := newTestClient(t, "http://127.0.0.1:1", initial)

	require.NoError(t, client.Logout(context.Background()))
	_, err := os.Stat(sessionPath)
	require.ErrorIs(t, err, os.ErrNotExist)

	status, statusErr := client.GetAuthStatus(context.Background())
	require.NoError(t, statusErr)
	require.Equal(t, false, status["authenticated"])

	// Idempotent when file is already gone
	require.NoError(t, client.Logout(context.Background()))
}

func TestLogin_DromStep2GetSendBySMSAndConfirm(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="tok1"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "s2_tok", Value: "step2-cookie", Path: "/"})
			http.Redirect(w, r, "/sign/s2/bli-tDrZz-UtPQ2RafK_ag?return=%2Fpersonal%2F", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/sign/s2/bli-tDrZz-UtPQ2RafK_ag":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<div class="signFormOuter step2"><div id="signForm">
				<h1 class="sign-form__title">Подтверждение входа</h1>
				<form method="GET" action="/sign/s2/bli-tDrZz-UtPQ2RafK_ag/send?sendBy=sms">
					<div class="sign-form__annotation">Код будет отправлен в СМС на телефон +7 91******82-27.</div>
					<input type="hidden" name="phone" value="GTCWNEL02_fWbE5pGapQ7A">
					<div class="buttons"><button type="submit" class="bzr-btn bzr-btn_style_info">Получить СМС-код</button></div>
					<input type="hidden" name="return" value="/personal/">
				</form>
			</div></div>`))
		case r.Method == http.MethodGet && r.URL.Path == "/sign/s2/bli-tDrZz-UtPQ2RafK_ag/send":
			require.Equal(t, "sms", r.URL.Query().Get("sendBy"))
			require.Equal(t, "GTCWNEL02_fWbE5pGapQ7A", r.URL.Query().Get("phone"))
			require.Equal(t, "/personal/", r.URL.Query().Get("return"))
			http.Redirect(w, r, "/sign/s2/bli-tDrZz-UtPQ2RafK_ag/confirm?phone=GTCWNEL02_fWbE5pGapQ7A&return=%2Fpersonal%2F&sendBy=sms", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/sign/s2/bli-tDrZz-UtPQ2RafK_ag/confirm":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<div class="signFormOuter"><div id="signForm">
				<h1 class="sign-form__title">Подтверждение входа</h1>
				<div class="notification-banner notification-banner_success sign-form-banner">
					<div class="notification-banner__content-wrapper">
						<div class="notification-banner__content">Подтверждение по телефону </div>
						<div>+7 91******82-27</div>
					</div>
				</div>
				<form method="POST" action="/sign/s2/bli-tDrZz-UtPQ2RafK_ag/confirm">
					<input id="code" name="code" type="text" autocomplete="one-time-code" inputmode="numeric">
					<button type="submit">Войти</button>
					<input type="hidden" name="phone" value="GTCWNEL02_fWbE5pGapQ7A">
					<input type="hidden" name="return" value="/personal/">
					<input type="hidden" name="sendBy" value="sms">
				</form>
			</div></div>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign/s2/bli-tDrZz-UtPQ2RafK_ag/confirm":
			c, err := r.Cookie("s2_tok")
			require.NoError(t, err)
			require.Equal(t, "step2-cookie", c.Value)
			require.NoError(t, r.ParseForm())
			require.Equal(t, "1234", r.FormValue("code"))
			require.Equal(t, "GTCWNEL02_fWbE5pGapQ7A", r.FormValue("phone"))
			require.Equal(t, "/personal/", r.FormValue("return"))
			require.Equal(t, "sms", r.FormValue("sendBy"))
			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "12345", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			_, _ = w.Write([]byte(`<html><body>OK</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			c, err := r.Cookie("uid")
			require.NoError(t, err)
			require.Equal(t, "12345", c.Value)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"briefs":[{"dialogId":1,"interlocutor":"Buyer"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := newTestClient(t, srv.URL, "")

	// Works even when user logged in by username (not phone) AND when hidden phone is an opaque token!
	res1, err := client.Login(context.Background(), LoginRequest{Login: "avto-planeta", Password: "secret"})
	require.NoError(t, err)
	require.Equal(t, false, res1["success"])
	require.Equal(t, true, res1["need_code"])
	require.Equal(t, "Подтверждение по телефону +7 91******82-27", res1["message"])

	res2, err := client.Login(context.Background(), LoginRequest{Login: "avto-planeta", Code: "1234"})
	require.NoError(t, err)
	require.Equal(t, true, res2["success"])
}
