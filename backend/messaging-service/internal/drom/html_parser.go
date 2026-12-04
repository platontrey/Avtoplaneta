package drom

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/PuerkitoBio/goquery"
	fhttp "github.com/bogdanfinn/fhttp"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding/charmap"

	"avtoplaneta/pkg/logger"
	"messaging-service/internal/domain"
)

// InboxBrief описывает элемент списка диалогов из API Drom.
type InboxBrief struct {
	DialogID        int    `json:"dialogId"`
	Interlocutor    string `json:"interlocutor"`
	LastMessageDate int64  `json:"lastMessageDate"`
	IsUnread        bool   `json:"isUnread"`
	URL             string `json:"url"`
	HTML            string `json:"html"`
}

// InboxListResponse представляет ответ списка диалогов Drom.
type InboxListResponse struct {
	Briefs []InboxBrief `json:"briefs"`
}

// APIResponse представляет ответ просмотра конкретного диалога Drom.
type APIResponse struct {
	Interlocutor        string `json:"interlocutor"`
	RelatedDialogsCount int    `json:"relatedDialogsCount"`
	HeaderHTML          string `json:"header"`
	DialogHTML          string `json:"dialog"`
}

type challengeForm struct {
	ActionURL    string
	CodeField    string
	HiddenFields map[string]string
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

func parsePartPrice(fullText, partTitle string) string {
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

func parseSubtitle(subTitle *goquery.Selection, dialog *domain.DromDialog) {
	if subTitle.Length() == 0 {
		return
	}
	if partLink := subTitle.Find("a"); partLink.Length() > 0 {
		dialog.PartTitle = strings.TrimSpace(partLink.Text())
		dialog.PartURL = strings.TrimSpace(partLink.AttrOr("href", ""))
	}

	fullText := strings.ReplaceAll(subTitle.Text(), "\u00a0", " ")
	if price := parsePartPrice(fullText, dialog.PartTitle); price != "" {
		dialog.PartPrice = price
	}
}

func parseHeaderHTML(headerHTML string, dialog *domain.DromDialog) {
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

	parseSubtitle(doc.Find(".bzr-dialog-header__sub-title"), dialog)

	if dialog.PartURL != "" {
		if m := bulletinURLRe.FindStringSubmatch(dialog.PartURL); len(m) > 1 {
			dialog.BulletinID = m[1]
		}
	}
}

func extractMessagesFromHTML(ctx context.Context, htmlContent, interlocutorName string) []domain.DromMessage {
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

func normalizeLogin(raw string) string {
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

func decodeBody(body []byte, contentType string) string {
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

func encodeCP1251String(s string) string {
	encoded, err := charmap.Windows1251.NewEncoder().Bytes([]byte(s))
	if err != nil {
		return s
	}
	return string(encoded)
}

// encodeFormValuesCP1251 кодирует параметры формы так, как это делает браузер для страницы windows-1251.
func encodeFormValuesCP1251(values url.Values) string {
	if len(values) == 0 {
		return ""
	}

	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var buf strings.Builder
	for _, k := range keys {
		keyEscaped := url.QueryEscape(encodeCP1251String(k))
		for _, v := range values[k] {
			if buf.Len() > 0 {
				buf.WriteByte('&')
			}
			buf.WriteString(keyEscaped)
			buf.WriteByte('=')
			buf.WriteString(url.QueryEscape(encodeCP1251String(v)))
		}
	}
	return buf.String()
}

func isCaptchaChallenge(resp *fhttp.Response, bodyStr string, doc *goquery.Document) bool {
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

func extractCodeForm(baseURL *url.URL, doc *goquery.Document, bodyStr string) (*challengeForm, bool) {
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

	return &challengeForm{
		ActionURL:    actionURL,
		CodeField:    codeField,
		HiddenFields: hiddenFields,
	}, true
}
