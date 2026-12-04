package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"golang.org/x/term"
)

const (
	dromSignURL        = "https://my.drom.ru/sign"
	defaultOutPath     = "../../messaging-service/drom_session.json"
	defaultWaitTimeout = 5 * time.Minute
)

var dromCookieURLs = []string{
	"https://my.drom.ru",
	"https://baza.drom.ru",
	"https://drom.ru",
}

// SessionCookie описывает одну cookie в формате drom_session.json.
type SessionCookie struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// SessionData соответствует формату файла drom_session.json для messaging-service.
type SessionData struct {
	Cookies []SessionCookie `json:"cookies"`
}

func main() {
	var (
		apiURL      = flag.String("api-url", strings.TrimSpace(os.Getenv("AVTOPLANETA_API_URL")), "Базовый URL сервера Avtoplaneta (например, https://avtoplaneta70.ru)")
		token       = flag.String("token", strings.TrimSpace(os.Getenv("AVTOPLANETA_TOKEN")), "JWT-токен Avtoplaneta (или env AVTOPLANETA_TOKEN)")
		email       = flag.String("email", "", "Email пользователя Avtoplaneta (если не передан -token)")
		password    = flag.String("password", "", "Пароль пользователя Avtoplaneta (если пусто — запрашивается скрытым вводом)")
		outPath     = flag.String("out", defaultOutPath, "Путь для сохранения файла drom_session.json")
		browserPath = flag.String("browser", "", "Путь к исполняемому файлу Chrome/Chromium (опционально)")
		timeout     = flag.Duration("timeout", defaultWaitTimeout, "Время ожидания ручного входа в окне браузера")
	)
	flag.Parse()

	if err := run(
		strings.TrimSpace(*apiURL),
		strings.TrimSpace(*token),
		strings.TrimSpace(*email),
		*password,
		strings.TrimSpace(*outPath),
		strings.TrimSpace(*browserPath),
		*timeout,
	); err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
}

func run(apiURL, token, email, password, outPath, browserPath string, timeout time.Duration) error {
	if outPath == "" {
		outPath = defaultOutPath
	}
	if timeout < 10*time.Second {
		timeout = 10 * time.Second
	}

	rootCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	fmt.Println("🌐 Запускаю видимое окно браузера для входа в Drom.ru...")
	fmt.Println("👉 Введите логин/пароль в открывшемся окне (при необходимости пройдите капчу или введите код из SMS).")

	cookies, err := captureCookiesWithBrowser(rootCtx, browserPath, timeout)
	if err != nil {
		return err
	}

	session := SessionData{Cookies: cookies}
	if err := writeSessionAtomic(outPath, session); err != nil {
		return fmt.Errorf("ошибка сохранения файла сессии %s: %w", outPath, err)
	}
	fmt.Printf("✅ Сессия Drom сохранена в файл: %s (cookie: %d шт.)\n", outPath, len(cookies))

	if apiURL != "" {
		httpClient := &http.Client{Timeout: 20 * time.Second}
		authToken := token
		if authToken == "" {
			fmt.Println("🔐 Получаем токен авторизации Avtoplaneta...")
			var loginErr error
			authToken, loginErr = obtainAvtoplanetaToken(rootCtx, httpClient, apiURL, email, password)
			if loginErr != nil {
				return loginErr
			}
		}

		fmt.Printf("☁️ Отправляем сессию на сервер %s...\n", apiURL)
		if uploadErr := uploadSessionToServer(rootCtx, httpClient, apiURL, authToken, session); uploadErr != nil {
			return uploadErr
		}
		fmt.Println("✅ Сессия успешно проверена и активирована на сервере Avtoplaneta!")
	}

	return nil
}

func captureCookiesWithBrowser(parentCtx context.Context, browserPath string, timeout time.Duration) ([]SessionCookie, error) {
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts,
		chromedp.VisibleWindow,
		chromedp.Flag("lang", "ru-RU"),
	)
	if browserPath != "" {
		opts = append(opts, chromedp.ExecPath(browserPath))
	}

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(parentCtx, opts...)
	defer cancelAlloc()

	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx)
	defer cancelBrowser()

	if _, err := chromedp.Run(browserCtx, chromedp.Navigate(dromSignURL)); err != nil {
		return nil, fmt.Errorf("не удалось открыть браузер на %s (проверьте наличие Chrome/Chromium или укажите -browser): %w", dromSignURL, err)
	}

	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		currentURL, locErr := chromedp.Run(browserCtx, chromedp.Location())
		if locErr != nil {
			if errors.Is(parentCtx.Err(), context.Canceled) {
				return nil, errors.New("вход отменён пользователем")
			}
			return nil, fmt.Errorf("окно браузера закрыто или потеряна связь: %w", locErr)
		}

		cookiesRes, cookieErr := chromedp.Call(browserCtx, network.GetCookies, network.GetCookiesParams{
			URLs: dromCookieURLs,
		})
		if cookieErr != nil {
			if errors.Is(parentCtx.Err(), context.Canceled) {
				return nil, errors.New("вход отменён пользователем")
			}
			return nil, fmt.Errorf("не удалось прочитать cookie из браузера: %w", cookieErr)
		}

		cookies := deduplicateDromCookies(cookiesRes.Cookies)
		if hasAuthenticatedSession(cookies, currentURL) {
			return cookies, nil
		}

		if time.Now().After(deadline) {
			return nil, fmt.Errorf("истекло время ожидания входа (%s)", timeout)
		}

		select {
		case <-parentCtx.Done():
			return nil, errors.New("вход отменён пользователем")
		case <-browserCtx.Done():
			return nil, errors.New("окно браузера было закрыто до завершения входа")
		case <-ticker.C:
		}
	}
}

func deduplicateDromCookies(raw []*network.Cookie) []SessionCookie {
	if len(raw) == 0 {
		return nil
	}

	order := make([]string, 0, len(raw))
	values := make(map[string]string, len(raw))

	for _, c := range raw {
		if c == nil {
			continue
		}
		domain := strings.ToLower(strings.TrimSpace(c.Domain))
		if !strings.Contains(domain, "drom.ru") {
			continue
		}
		name := strings.TrimSpace(c.Name)
		val := strings.TrimSpace(c.Value)
		if name == "" || val == "" {
			continue
		}
		if _, exists := values[name]; !exists {
			order = append(order, name)
		}
		values[name] = val
	}

	if len(order) == 0 {
		return nil
	}

	result := make([]SessionCookie, 0, len(order))
	for _, name := range order {
		result = append(result, SessionCookie{
			Name:  name,
			Value: values[name],
		})
	}
	return result
}

func hasAuthenticatedSession(cookies []SessionCookie, currentURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(currentURL))
	if err != nil {
		return false
	}

	host := strings.ToLower(parsed.Hostname())
	path := strings.ToLower(parsed.Path)
	if host != "drom.ru" && !strings.HasSuffix(host, ".drom.ru") {
		return false
	}
	if strings.Contains(path, "/sign") || strings.Contains(path, "/verify") {
		return false
	}

	for _, c := range cookies {
		if strings.TrimSpace(c.Value) == "" {
			continue
		}
		switch c.Name {
		case "uid", "login", "boobs":
			return true
		}
	}
	return false
}

func writeSessionAtomic(outPath string, payload SessionData) error {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("сериализация JSON: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(outPath)
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0750); err != nil {
		return fmt.Errorf("создание директории: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".drom_session.*.tmp")
	if err != nil {
		return fmt.Errorf("создание временного файла: %w", err)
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
		return fmt.Errorf("установка прав доступа: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("запись временного файла: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("синхронизация файла на диск: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("закрытие временного файла: %w", err)
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return fmt.Errorf("переименование файла: %w", err)
	}
	cleanup = false
	return nil
}

func obtainAvtoplanetaToken(ctx context.Context, client *http.Client, apiURL, email, password string) (string, error) {
	if email == "" {
		fmt.Print("Email в Avtoplaneta (администратор/менеджер): ")
		reader := bufio.NewReader(os.Stdin)
		line, readErr := reader.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return "", fmt.Errorf("ошибка чтения email: %w", readErr)
		}
		email = strings.TrimSpace(line)
	}

	if password == "" {
		fmt.Print("Пароль в Avtoplaneta: ")
		rawPass, passErr := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if passErr != nil {
			return "", fmt.Errorf("ошибка чтения пароля: %w", passErr)
		}
		password = strings.TrimSpace(string(rawPass))
	}

	if email == "" || password == "" {
		return "", errors.New("email и пароль Avtoplaneta обязательны при отсутствии -token")
	}

	reqBody, err := json.Marshal(map[string]string{
		"email":    email,
		"password": password,
	})
	if err != nil {
		return "", fmt.Errorf("подготовка запроса входа: %w", err)
	}

	loginURL := strings.TrimRight(apiURL, "/") + "/api/v1/auth/login"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, loginURL, bytes.NewReader(reqBody))
	if err != nil {
		return "", fmt.Errorf("создание запроса входа: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("сетевая ошибка входа в Avtoplaneta: %w", err)
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if readErr != nil {
		return "", fmt.Errorf("чтение ответа входа Avtoplaneta: %w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("сервер Avtoplaneta вернул HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var authResp struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &authResp); err != nil {
		return "", fmt.Errorf("некорректный JSON ответа входа: %w", err)
	}
	tok := strings.TrimSpace(authResp.Token)
	if tok == "" {
		tok = strings.TrimSpace(authResp.AccessToken)
	}
	if tok == "" {
		return "", errors.New("сервер Avtoplaneta не вернул JWT-токен")
	}
	return tok, nil
}

func uploadSessionToServer(ctx context.Context, client *http.Client, apiURL, token string, payload SessionData) error {
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("сериализация сессии для отправки: %w", err)
	}

	sessionURL := strings.TrimRight(apiURL, "/") + "/api/v1/messaging/drom/auth/session"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sessionURL, bytes.NewReader(rawPayload))
	if err != nil {
		return fmt.Errorf("создание запроса сохранения сессии: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("сетевая ошибка загрузки сессии на сервер: %w", err)
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if readErr != nil {
		return fmt.Errorf("чтение ответа сохранения сессии: %w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("сервер отклонил сессию (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var result struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("некорректный JSON ответа сохранения сессии: %w", err)
	}
	if !result.Success {
		if result.Error != "" {
			return fmt.Errorf("сервер не принял сессию Drom: %s", result.Error)
		}
		return fmt.Errorf("сервер не принял сессию Drom: %s", strings.TrimSpace(string(body)))
	}
	return nil
}
