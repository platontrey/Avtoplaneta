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

	res, err := client.Login(context.Background(), "avto-planeta", "secret", "")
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
	res, err := client.Login(context.Background(), "avto-planeta", "secret", "")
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
	res, err := client.Login(context.Background(), "Автопланета", " Пароль 123 ", "")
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

	res, err := client.Login(context.Background(), "avto-planeta", "secret", "")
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

	res1, err := client.Login(context.Background(), "+7 (999) 111-22-33", "secret", "")
	require.NoError(t, err)
	require.Equal(t, false, res1["success"])
	require.Equal(t, true, res1["need_code"])

	res2, err := client.Login(context.Background(), "+7 (999) 111-22-33", "secret", "123456")
	require.NoError(t, err)
	require.Equal(t, true, res2["success"])

	saved, err := client.store.Read()
	require.NoError(t, err)
	require.NotEmpty(t, saved.Cookies)
}

func TestLogin_ExpiredTwoFactorSession(t *testing.T) {
	client, _ := newTestClient(t, "http://127.0.0.1:1", "")
	res, err := client.Login(context.Background(), "+79991112233", "secret", "123456")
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
	res, err := client.Login(context.Background(), "avto-planeta", "secret", "")
	require.NoError(t, err)
	require.Equal(t, true, res["success"])
}
