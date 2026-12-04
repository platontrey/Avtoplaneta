package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/chromedp/cdproto/network"
)

func TestDeduplicateDromCookies(t *testing.T) {
	raw := []*network.Cookie{
		nil,
		{Name: "other", Value: "ignored", Domain: ".google.com"},
		{Name: "ring", Value: "old-ring", Domain: ".drom.ru"},
		{Name: "uid", Value: "12345", Domain: "my.drom.ru"},
		{Name: "empty", Value: "   ", Domain: ".drom.ru"},
		{Name: "ring", Value: "new-ring", Domain: ".drom.ru"},
	}

	cookies := deduplicateDromCookies(raw)
	if len(cookies) != 2 {
		t.Fatalf("expected 2 cookies, got %d: %+v", len(cookies), cookies)
	}
	if cookies[0].Name != "ring" || cookies[0].Value != "new-ring" {
		t.Errorf("expected latest ring cookie, got %+v", cookies[0])
	}
	if cookies[1].Name != "uid" || cookies[1].Value != "12345" {
		t.Errorf("expected uid=12345, got %+v", cookies[1])
	}
}

func TestHasAuthenticatedSession(t *testing.T) {
	anonCookies := []SessionCookie{{Name: "ring", Value: "anon"}}
	authCookies := []SessionCookie{{Name: "ring", Value: "anon"}, {Name: "uid", Value: "777"}}

	cases := []struct {
		name    string
		cookies []SessionCookie
		url     string
		want    bool
	}{
		{name: "sign page", cookies: authCookies, url: "https://my.drom.ru/sign", want: false},
		{name: "verify captcha page", cookies: authCookies, url: "https://my.drom.ru/verify", want: false},
		{name: "foreign domain", cookies: authCookies, url: "https://example.com/personal/", want: false},
		{name: "only anonymous ring", cookies: anonCookies, url: "https://my.drom.ru/personal/", want: false},
		{name: "valid personal session", cookies: authCookies, url: "https://my.drom.ru/personal/", want: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasAuthenticatedSession(tc.cookies, tc.url); got != tc.want {
				t.Errorf("hasAuthenticatedSession(..., %q) = %v, want %v", tc.url, got, tc.want)
			}
		})
	}
}

func TestWriteSessionAtomic(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "nested", "drom_session.json")
	payload := SessionData{
		Cookies: []SessionCookie{
			{Name: "ring", Value: "r1"},
			{Name: "uid", Value: "42"},
		},
	}

	if err := writeSessionAtomic(outPath, payload); err != nil {
		t.Fatalf("writeSessionAtomic failed: %v", err)
	}

	info, err := os.Stat(outPath)
	if err != nil {
		t.Fatalf("stat failed: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("expected mode 0600, got %o", info.Mode().Perm())
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	var decoded SessionData
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(decoded.Cookies) != 2 || decoded.Cookies[1].Value != "42" {
		t.Errorf("unexpected decoded payload: %+v", decoded)
	}
}

func TestObtainAvtoplanetaTokenAndUploadSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/login":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"jwt-test-token"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/messaging/drom/auth/session":
			if r.Header.Get("Authorization") != "Bearer jwt-test-token" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			var session SessionData
			if err := json.NewDecoder(r.Body).Decode(&session); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if len(session.Cookies) == 0 || session.Cookies[0].Name != "uid" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"success":false,"error":"invalid cookies"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	client := srv.Client()

	tok, err := obtainAvtoplanetaToken(ctx, client, srv.URL, "admin@avtoplaneta70.ru", "secret")
	if err != nil {
		t.Fatalf("obtainAvtoplanetaToken failed: %v", err)
	}
	if tok != "jwt-test-token" {
		t.Fatalf("expected jwt-test-token, got %q", tok)
	}

	err = uploadSessionToServer(ctx, client, srv.URL, tok, SessionData{
		Cookies: []SessionCookie{{Name: "uid", Value: "123"}},
	})
	if err != nil {
		t.Fatalf("uploadSessionToServer failed: %v", err)
	}

	err = uploadSessionToServer(ctx, client, srv.URL, tok, SessionData{
		Cookies: []SessionCookie{{Name: "ring", Value: "only-ring"}},
	})
	if err == nil {
		t.Fatalf("expected error when server rejects session")
	}
}
