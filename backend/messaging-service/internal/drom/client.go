package drom

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"messaging-service/internal/domain"
)

const (
	// DefaultBaseURL — базовый адрес личного кабинета Drom.
	DefaultBaseURL = "https://my.drom.ru"
	// UserAgent — стандартный заголовок браузера для запросов к Drom.
	UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

	listPath          = "/personal/messaging/inbox-list?ajax=1&fromIndex=0&count=50&list=personal"
	viewPathFormat    = "/personal/messaging/view?dialogId=%s&json=true&flat-layout=false&ajax=1"
	postPathFormat    = "/personal/messaging/view?dialogId=%s&ajax=1"
	signPath          = "/sign"
	loginPostPath     = "/sign?login_by_password=1"
	maxBodyBytes      = 5 << 20
	pendingLoginTTL   = 5 * time.Minute
	pendingKeyPrefix  = "drom:login:pending:"
)

var (
	bulletinMetaRegex = regexp.MustCompile(`bulletin:(\d+)`)
	bulletinJSONRegex = regexp.MustCompile(`["']bullId["']\s*:\s*(\d+)`)
)

// Client определяет контракт интеграции с сообщениями и авторизацией Drom.ru.
type Client interface {
	GetBriefs(ctx context.Context) ([]domain.DromDialog, error)
	GetMessages(ctx context.Context, dialogID string) ([]domain.DromMessage, *domain.DromDialog, error)
	SendMessage(ctx context.Context, dialogID, content string) (*domain.DromMessage, error)
	GetAuthStatus(ctx context.Context) (map[string]interface{}, error)
	Login(ctx context.Context, login, password, code string) (map[string]interface{}, error)
	SaveSession(ctx context.Context, rawSession []byte) error
}

// HTTPClient реализует Client поверх HTTP-запросов к my.drom.ru и файлового хранилища cookie.
type HTTPClient struct {
	redis     *redis.Client
	store     *sessionStore
	baseURL   string
	transport http.RoundTripper
	pendingMu sync.Mutex
	pending   map[string]pendingLogin
}

// NewClient создает новый клиент Drom с Redis (для 2FA) и файлом хранения cookie.
func NewClient(redisClient *redis.Client, sessionFile string) *HTTPClient {
	return &HTTPClient{
		redis:   redisClient,
		store:   newSessionStore(sessionFile),
		baseURL: DefaultBaseURL,
		pending: make(map[string]pendingLogin),
	}
}

func (c *HTTPClient) dromURL(path string) string {
	base := strings.TrimRight(c.baseURL, "/")
	if base == "" {
		base = DefaultBaseURL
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

func (c *HTTPClient) newHTTPClient(jar http.CookieJar, timeout time.Duration) *http.Client {
	return &http.Client{
		Jar:       jar,
		Timeout:   timeout,
		Transport: c.transport,
	}
}

func validateHTTPResponse(resp *http.Response, body []byte) error {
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

func (c *HTTPClient) makeRequestWithCookies(ctx context.Context, reqURL string, cookies []SessionCookie) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	for _, cookie := range cookies {
		req.AddCookie(&http.Cookie{
			Name:  cookie.Name,
			Value: cookie.Value,
		})
	}

	client := c.newHTTPClient(nil, 15*time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if readErr != nil {
		return nil, fmt.Errorf("read drom response: %w", readErr)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("drom API returned status: %d", resp.StatusCode)
	}

	if err := validateHTTPResponse(resp, body); err != nil {
		return nil, err
	}

	return body, nil
}

func (c *HTTPClient) makeRequest(ctx context.Context, reqURL string) ([]byte, error) {
	session, err := c.store.Read()
	if err != nil {
		return nil, err
	}
	return c.makeRequestWithCookies(ctx, reqURL, session.Cookies)
}

func (c *HTTPClient) verifyCookies(ctx context.Context, cookies []SessionCookie) (int, error) {
	if len(cookies) == 0 {
		return 0, errors.New("empty drom cookies")
	}
	body, err := c.makeRequestWithCookies(ctx, c.dromURL(listPath), cookies)
	if err != nil {
		return 0, err
	}

	var response InboxListResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return 0, fmt.Errorf("failed to parse drom briefs during verification: %w", err)
	}
	return len(response.Briefs), nil
}

// GetBriefs загружает список диалогов Drom.
func (c *HTTPClient) GetBriefs(ctx context.Context) ([]domain.DromDialog, error) {
	body, err := c.makeRequest(ctx, c.dromURL(listPath))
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

// GetMessages загружает историю сообщений и метаданные объявления для диалога.
func (c *HTTPClient) GetMessages(ctx context.Context, dialogID string) ([]domain.DromMessage, *domain.DromDialog, error) {
	reqURL := c.dromURL(fmt.Sprintf(viewPathFormat, url.QueryEscape(dialogID)))
	body, err := c.makeRequest(ctx, reqURL)
	if err != nil {
		return nil, nil, err
	}

	var apiResp APIResponse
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
		parseHeaderHTML(apiResp.HeaderHTML, dialogMeta)
	}

	messages := extractMessagesFromHTML(ctx, apiResp.DialogHTML, dialogMeta.Interlocutor)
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

// SendMessage отправляет текстовое сообщение в указанный диалог Drom.
func (c *HTTPClient) SendMessage(ctx context.Context, dialogID, content string) (*domain.DromMessage, error) {
	msgID, err := c.sendMessageToAPI(ctx, dialogID, content)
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

func (c *HTTPClient) sendMessageToAPI(ctx context.Context, dialogID, text string) (int64, error) {
	session, err := c.store.Read()
	if err != nil {
		return 0, err
	}

	postURL := c.dromURL(fmt.Sprintf(postPathFormat, url.QueryEscape(dialogID)))
	originURL := c.dromURL("")
	refererURL := c.dromURL(fmt.Sprintf("/personal/messaging/view?dialogId=%s", url.QueryEscape(dialogID)))

	formData := url.Values{}
	formData.Set("dialogId", dialogID)
	formData.Set("message", text)
	formData.Set("post", "Отправить")
	formData.Set("ajax", "1")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL, strings.NewReader(formData.Encode()))
	if err != nil {
		return 0, err
	}

	req.Header.Set("User-Agent", UserAgent)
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

	client := c.newHTTPClient(nil, 15*time.Second)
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

	if err := validateHTTPResponse(resp, bodyBytes); err != nil {
		return 0, err
	}

	var result struct {
		StatusCode      int    `json:"statusCode"`
		SendingStatus   string `json:"sendingStatus"`
		LatestMessageID int64  `json:"latestMessageId"`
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
	return result.LatestMessageID, nil
}
