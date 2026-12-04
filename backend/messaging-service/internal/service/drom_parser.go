package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html/charset"

	"avtoplaneta/pkg/logger"
	"messaging-service/internal/domain"
)

const (
	DromSessionFile = "drom_session.json"
	DromListURL     = "https://my.drom.ru/personal/messaging/inbox-list?ajax=1&fromIndex=0&count=50&list=personal"
	DromViewURL     = "https://my.drom.ru/personal/messaging/view?dialogId=%s&json=true&flat-layout=false&ajax=1"
	DromPostURL     = "https://my.drom.ru/personal/messaging/view"
	DromUserAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
)

type InboxBrief struct {
	DialogID        int    `json:"dialogId"`
	Interlocutor    string `json:"interlocutor"`
	LastMessageDate int64  `json:"lastMessageDate"`
	IsUnread        bool   `json:"isUnread"`
	URL             string `json:"url"`
	HTML            string `json:"html"`
}

type InboxListResponse struct {
	Briefs []InboxBrief `json:"briefs"`
}

type DromApiResponse struct {
	Interlocutor        string `json:"interlocutor"`
	RelatedDialogsCount int    `json:"relatedDialogsCount"`
	HeaderHTML          string `json:"header"`
	DialogHTML          string `json:"dialog"`
}

type SessionCookie struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type SessionData struct {
	Cookies []SessionCookie `json:"cookies"`
}

var (
	styleURLRegex   = regexp.MustCompile(`url\(([^)]+)\)`)
	bulletinURLRe   = regexp.MustCompile(`-(\d+)\.html`)
	csrfTokenRegexs = []*regexp.Regexp{
		regexp.MustCompile(`<input[^>]*name=["']csrfToken["'][^>]*value=["']([^"']+)["']`),
		regexp.MustCompile(`<input[^>]*value=["']([^"']+)["'][^>]*name=["']csrfToken["']`),
		regexp.MustCompile(`name=["']csrfToken["']\s+type=["']hidden["']\s+value=["']([^"']+)["']`),
	}
)

func parseBriefHTML(htmlSnippet string, dialog *domain.DromDialog) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlSnippet))
	if err != nil {
		return
	}

	if imgSel := doc.Find(".dialog-brief__image"); imgSel.Length() > 0 {
		style, _ := imgSel.Attr("style")
		if m := styleURLRegex.FindStringSubmatch(style); len(m) > 1 {
			dialog.PartPhotoURL = strings.Trim(m[1], `"' `)
		}
	}

	if msg := strings.TrimSpace(doc.Find(".dialog-brief__latest_msg").Text()); msg != "" {
		dialog.LastMessage = &msg
	}

	if dt := strings.TrimSpace(doc.Find(".bzr-dialog__message-dt").Text()); dt != "" && dialog.LastMessageAt == "" {
		dialog.LastMessageAt = dt
	}
}

func parseDromPartPrice(fullText, partTitle string) string {
	if idx := strings.Index(fullText, "•"); idx != -1 {
		return strings.TrimSpace(fullText[:idx])
	}
	if idx := strings.Index(fullText, "р."); idx != -1 {
		return strings.TrimSpace(fullText[:idx+len("р.")])
	}
	if partTitle != "" {
		pricePart := strings.TrimSpace(strings.ReplaceAll(fullText, partTitle, ""))
		return strings.Trim(pricePart, " •\t\r\n")
	}
	return ""
}

func parseDromSubtitle(subTitle *goquery.Selection, dialog *domain.DromDialog) {
	if subTitle.Length() == 0 {
		return
	}
	if partLink := subTitle.Find("a"); partLink.Length() > 0 {
		dialog.PartTitle = strings.TrimSpace(partLink.Text())
		dialog.PartURL = strings.TrimSpace(partLink.AttrOr("href", ""))
	}

	fullText := strings.ReplaceAll(subTitle.Text(), "\u00a0", " ")
	if price := parseDromPartPrice(fullText, dialog.PartTitle); price != "" {
		dialog.PartPrice = price
	}
}

func parseDromHeaderHTML(headerHTML string, dialog *domain.DromDialog) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(headerHTML))
	if err != nil {
		return
	}

	if nick := strings.TrimSpace(doc.Find(".userNick a").Text()); nick != "" {
		dialog.Interlocutor = nick
	}

	if rating := strings.TrimSpace(doc.Find(".userRating a, .ratingPositive, .ratingNegative, .userRating").First().Text()); rating != "" {
		dialog.UserRating = rating
	}

	if status := strings.TrimSpace(doc.Find("[data-role='last-seen'], .bzr-dialog__user-meta").Text()); status != "" {
		dialog.UserStatus = status
	}

	parseDromSubtitle(doc.Find(".bzr-dialog-header__sub-title"), dialog)

	if dialog.PartURL != "" {
		if m := bulletinURLRe.FindStringSubmatch(dialog.PartURL); len(m) > 1 {
			dialog.BulletinID = m[1]
		}
	}
}

func extractDromMessagesFromHTML(ctx context.Context, htmlContent, interlocutorName string) []domain.DromMessage {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		slog.WarnContext(ctx, "Failed to parse Drom HTML", logger.Err(err))
		return nil
	}

	var messages []domain.DromMessage

	bzrContainers := doc.Find(".bzr-dialog__msg-container")
	if bzrContainers.Length() > 0 {
		bzrContainers.Each(func(i int, s *goquery.Selection) {
			messageID, _ := s.Attr("data-message-id")
			block := s.Find(".bzr-dialog__message")
			if block.Length() == 0 {
				block = s
			}

			text := strings.TrimSpace(block.Find(".bzr-dialog__text").Text())
			if text == "" {
				text = strings.TrimSpace(block.Find(".message-text").Text())
			}
			if text == "" {
				text = "[Вложение]"
			}

			timeStr := strings.TrimSpace(block.Find(".bzr-dialog__message-dt").Text())
			if timeStr == "" {
				timeStr = strings.TrimSpace(block.Find(".message-time").Text())
			}

			isOutgoing := block.HasClass("bzr-dialog__message_out") || block.HasClass("message-outgoing")
			author := interlocutorName
			direction := "incoming"
			if isOutgoing {
				author = "Я"
				direction = "outgoing"
			}

			isRead := false
			if val, ok := block.Find(".bzr-dialog__message-check").Attr("data-state"); ok && val == "read" {
				isRead = true
			} else if isOutgoing {
				isRead = true
			}

			messages = append(messages, domain.DromMessage{
				ID:        int64(i + 1),
				MessageID: messageID,
				Author:    author,
				Direction: direction,
				Time:      timeStr,
				Text:      text,
				IsRead:    isRead,
				CreatedAt: time.Now().Format("2006-01-02T15:04:05Z"),
			})
		})
		return messages
	}

	doc.Find(".message-item").Each(func(i int, s *goquery.Selection) {
		messageID, _ := s.Attr("data-message-id")
		text := strings.TrimSpace(s.Find(".message-text").Text())
		timeStr := strings.TrimSpace(s.Find(".message-time").Text())
		isOutgoing := s.HasClass("message-outgoing")

		author := interlocutorName
		direction := "incoming"
		if isOutgoing {
			author = "Я"
			direction = "outgoing"
		}

		messages = append(messages, domain.DromMessage{
			ID:        int64(i + 1),
			MessageID: messageID,
			Author:    author,
			Direction: direction,
			Time:      timeStr,
			Text:      text,
			IsRead:    true,
			CreatedAt: time.Now().Format("2006-01-02T15:04:05Z"),
		})
	})

	return messages
}

func extractCSRFTokenFromBody(body []byte, doc *goquery.Document) string {
	if doc != nil {
		if val, exists := doc.Find("input[name='csrfToken']").Attr("value"); exists && val != "" {
			return strings.TrimSpace(val)
		}
		if val, exists := doc.Find("#csrfToken").Attr("value"); exists && val != "" {
			return strings.TrimSpace(val)
		}
	}
	for _, re := range csrfTokenRegexs {
		if m := re.FindSubmatch(body); len(m) > 1 {
			return string(m[1])
		}
	}
	return ""
}

type dromChallengeForm struct {
	ActionURL    string
	CodeField    string
	HiddenFields map[string]string
}

func normalizeDromLogin(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	digits := 0
	for _, r := range trimmed {
		switch {
		case unicode.IsDigit(r):
			digits++
		case r == '+' || r == ' ' || r == '-' || r == '(' || r == ')':
		default:
			return trimmed
		}
	}

	if digits < 7 {
		return trimmed
	}

	var b strings.Builder
	b.Grow(len(trimmed))
	for _, r := range trimmed {
		if r == ' ' || r == '-' || r == '(' || r == ')' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func decodeDromBody(body []byte, contentType string) string {
	reader, err := charset.NewReader(bytes.NewReader(body), contentType)
	if err != nil {
		return string(body)
	}
	decoded, readErr := io.ReadAll(reader)
	if readErr != nil || len(decoded) == 0 {
		return string(body)
	}
	return string(decoded)
}

func isDromCaptchaChallenge(resp *http.Response, bodyStr string, doc *goquery.Document) bool {
	if resp != nil {
		if resp.Request != nil && resp.Request.URL != nil {
			if strings.Contains(strings.ToLower(resp.Request.URL.Path), "/verify") {
				return true
			}
		}
		if resp.Header.Get("X-Bottopotamus-Verify") != "" {
			return true
		}
	}

	if doc != nil && doc.Find("input[name='g-recaptcha-response'], form[action*='/verify'], #send-button, .captcha, .g-recaptcha, .smart-captcha").Length() > 0 {
		return true
	}

	lower := strings.ToLower(bodyStr)
	return strings.Contains(lower, "g-recaptcha-response") || strings.Contains(lower, `action="/verify"`)
}

func inspectSessionCookies(jar http.CookieJar) ([]SessionCookie, bool, bool) {
	return inspectSessionCookiesForURL(jar)
}

func inspectSessionCookiesForURL(jar http.CookieJar, extraURLs ...string) ([]SessionCookie, bool, bool) {
	seenCookies := make(map[string]bool)
	var sessionCookies []SessionCookie
	hasRing := false
	hasAuthCookie := false

	targetURLs := make([]string, 0, len(extraURLs)+3)
	targetURLs = append(targetURLs, extraURLs...)
	targetURLs = append(targetURLs, "https://my.drom.ru", "https://baza.drom.ru", "https://drom.ru")

	for _, hostURL := range targetURLs {
		if strings.TrimSpace(hostURL) == "" {
			continue
		}
		u, err := url.Parse(hostURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			continue
		}
		for _, c := range jar.Cookies(u) {
			val := strings.TrimSpace(c.Value)
			if !seenCookies[c.Name] {
				seenCookies[c.Name] = true
				sessionCookies = append(sessionCookies, SessionCookie{
					Name:  c.Name,
					Value: c.Value,
				})
			}
			if (c.Name == "ring" || c.Name == "ring_session") && val != "" {
				hasRing = true
			}
			if (c.Name == "uid" || c.Name == "login" || c.Name == "boobs") && val != "" {
				hasAuthCookie = true
			}
		}
	}
	return sessionCookies, hasAuthCookie, hasRing
}

func extractDromCodeForm(baseURL *url.URL, doc *goquery.Document, bodyStr string) (*dromChallengeForm, bool) {
	if doc == nil {
		return nil, false
	}

	codeInput := doc.Find("input[name='code'], input[name='smsCode'], input[name='confirmCode'], input[name='verification_code'], #code, .code-input").First()
	if codeInput.Length() == 0 {
		lower := strings.ToLower(bodyStr)
		hasConfirmPhrase := strings.Contains(lower, "код подтверждения") ||
			strings.Contains(lower, "код из sms") ||
			strings.Contains(lower, "код из смс") ||
			strings.Contains(lower, "подтверждение входа") ||
			strings.Contains(lower, "код в telegram")
		if !hasConfirmPhrase {
			return nil, false
		}
		doc.Find("form input").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
			inputType := strings.ToLower(strings.TrimSpace(sel.AttrOr("type", "text")))
			name := strings.TrimSpace(sel.AttrOr("name", ""))
			if name == "" || name == "sign" || name == "password" {
				return true
			}
			if inputType == "text" || inputType == "tel" || inputType == "number" || inputType == "" {
				codeInput = sel
				return false
			}
			return true
		})
		if codeInput.Length() == 0 {
			return nil, false
		}
	}

	form := codeInput.Closest("form")
	if form.Length() == 0 {
		form = doc.Find("form").First()
	}

	actionURL := ""
	if baseURL != nil {
		actionURL = baseURL.String()
	}
	if form.Length() > 0 {
		if rawAction, exists := form.Attr("action"); exists && strings.TrimSpace(rawAction) != "" {
			if baseURL != nil {
				if parsedAction, err := url.Parse(strings.TrimSpace(rawAction)); err == nil {
					actionURL = baseURL.ResolveReference(parsedAction).String()
				}
			} else {
				actionURL = strings.TrimSpace(rawAction)
			}
		}
	}

	hiddenFields := make(map[string]string)
	scope := form
	if scope.Length() == 0 {
		scope = doc.Selection
	}
	scope.Find("input[type='hidden']").Each(func(_ int, sel *goquery.Selection) {
		name := strings.TrimSpace(sel.AttrOr("name", ""))
		if name != "" {
			hiddenFields[name] = sel.AttrOr("value", "")
		}
	})

	codeField := strings.TrimSpace(codeInput.AttrOr("name", ""))
	if codeField == "" {
		codeField = "code"
	}

	return &dromChallengeForm{
		ActionURL:    actionURL,
		CodeField:    codeField,
		HiddenFields: hiddenFields,
	}, true
}

func parseDromCookies(raw []byte) []SessionCookie {
	var session SessionData
	if err := json.Unmarshal(raw, &session); err == nil && len(session.Cookies) > 0 {
		return deduplicateSessionCookies(session.Cookies)
	}

	var cookies []SessionCookie
	if err := json.Unmarshal(raw, &cookies); err == nil && len(cookies) > 0 {
		return deduplicateSessionCookies(cookies)
	}

	rawStr := string(raw)
	if cookieHeader, ok := extractCookieFromCurl(rawStr); ok {
		return deduplicateSessionCookies(parseRawCookieHeader(cookieHeader))
	}

	if netscape := parseNetscapeCookies(rawStr); len(netscape) > 0 {
		return deduplicateSessionCookies(netscape)
	}

	return deduplicateSessionCookies(parseRawCookieHeader(rawStr))
}

func isCookieAttributeName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "path", "domain", "expires", "max-age", "samesite", "secure", "httponly", "priority", "partitioned":
		return true
	default:
		return false
	}
}

func deduplicateSessionCookies(cookies []SessionCookie) []SessionCookie {
	if len(cookies) == 0 {
		return nil
	}

	order := make([]string, 0, len(cookies))
	values := make(map[string]string, len(cookies))

	for _, c := range cookies {
		name := strings.TrimSpace(c.Name)
		val := strings.TrimSpace(c.Value)
		if name == "" || val == "" || isCookieAttributeName(name) {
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

func extractCookieFromCurl(rawStr string) (string, bool) {
	trimmed := strings.TrimSpace(rawStr)
	if trimmed == "" {
		return "", false
	}

	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "curl ") && !strings.HasPrefix(lower, "curl\t") && !strings.HasPrefix(lower, "curl\n") && !strings.HasPrefix(lower, "curl\r") {
		return "", false
	}

	normalized := strings.NewReplacer(
		"\\\r\n", " ",
		"\\\n", " ",
		"^\r\n", " ",
		"^\n", " ",
	).Replace(trimmed)

	isCmdFormat := strings.Contains(normalized, `^"`)
	if isCmdFormat {
		normalized = strings.NewReplacer(
			`^"`, `"`,
			`^'`, `'`,
			`^^`, `^`,
			`^&`, `&`,
			`^;`, `;`,
			`^=`, `=`,
			`^%`, `%`,
		).Replace(normalized)
	}

	args := splitShellArgs(normalized)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-H" || arg == "--header":
			if i+1 < len(args) {
				i++
				hdr := strings.TrimSpace(args[i])
				if strings.HasPrefix(strings.ToLower(hdr), "cookie:") {
					val := strings.TrimSpace(hdr[len("cookie:"):])
					if val != "" {
						return val, true
					}
				}
			}
		case strings.HasPrefix(arg, "--header="):
			hdr := strings.TrimSpace(arg[len("--header="):])
			if strings.HasPrefix(strings.ToLower(hdr), "cookie:") {
				val := strings.TrimSpace(hdr[len("cookie:"):])
				if val != "" {
					return val, true
				}
			}
		case arg == "-b" || arg == "--cookie":
			if i+1 < len(args) {
				i++
				val := strings.TrimSpace(args[i])
				if strings.Contains(val, "=") {
					return val, true
				}
			}
		case strings.HasPrefix(arg, "--cookie="):
			val := strings.TrimSpace(arg[len("--cookie="):])
			if strings.Contains(val, "=") {
				return val, true
			}
		}
	}
	return "", false
}

func splitShellArgs(s string) []string {
	var args []string
	var buf strings.Builder
	inSingle := false
	inDouble := false
	hasToken := false

	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case inSingle:
			if ch == '\'' {
				inSingle = false
			} else {
				buf.WriteByte(ch)
			}
		case inDouble:
			if ch == '\\' && i+1 < len(s) {
				next := s[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' {
					buf.WriteByte(next)
					i++
					continue
				}
			}
			if ch == '"' {
				inDouble = false
			} else {
				buf.WriteByte(ch)
			}
		default:
			switch ch {
			case '\'':
				inSingle = true
				hasToken = true
			case '"':
				inDouble = true
				hasToken = true
			case '\\':
				if i+1 < len(s) {
					i++
					buf.WriteByte(s[i])
					hasToken = true
				}
			case ' ', '\t', '\r', '\n':
				if hasToken {
					args = append(args, buf.String())
					buf.Reset()
					hasToken = false
				}
			default:
				buf.WriteByte(ch)
				hasToken = true
			}
		}
	}

	if hasToken {
		args = append(args, buf.String())
	}
	return args
}

func parseNetscapeCookies(rawStr string) []SessionCookie {
	var dromCookies []SessionCookie
	var allCookies []SessionCookie

	for _, line := range strings.Split(rawStr, "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#HttpOnly_") {
			line = strings.TrimPrefix(trimmed, "#HttpOnly_")
		} else if strings.HasPrefix(trimmed, "#") {
			continue
		}

		fields := strings.Split(line, "\t")
		if len(fields) < 7 {
			continue
		}

		domain := strings.ToLower(strings.TrimSpace(fields[0]))
		name := strings.TrimSpace(fields[5])
		val := strings.TrimSpace(fields[6])
		if name == "" || val == "" {
			continue
		}

		cookie := SessionCookie{Name: name, Value: val}
		allCookies = append(allCookies, cookie)
		if strings.Contains(domain, "drom.ru") {
			dromCookies = append(dromCookies, cookie)
		}
	}

	if len(dromCookies) > 0 {
		return dromCookies
	}
	return allCookies
}

func parseRawCookieHeader(cookieStr string) []SessionCookie {
	cookieStr = strings.TrimSpace(cookieStr)
	cookieStr = strings.Trim(cookieStr, `"'`)
	if strings.HasPrefix(strings.ToLower(cookieStr), "cookie:") {
		cookieStr = strings.TrimSpace(cookieStr[7:])
	}

	var cookies []SessionCookie
	for _, part := range strings.Split(cookieStr, ";") {
		if cookie, ok := parseCookiePair(part); ok {
			cookies = append(cookies, cookie)
		}
	}
	return cookies
}

func parseCookiePair(part string) (SessionCookie, bool) {
	part = strings.TrimSpace(part)
	if strings.HasPrefix(strings.ToLower(part), "cookie:") {
		part = strings.TrimSpace(part[7:])
	}

	idx := strings.Index(part, "=")
	if idx <= 0 {
		return SessionCookie{}, false
	}

	name := strings.TrimSpace(part[:idx])
	val := strings.Trim(strings.TrimSpace(part[idx+1:]), `"'`)
	if name == "" || val == "" {
		return SessionCookie{}, false
	}

	return SessionCookie{Name: name, Value: val}, true
}
