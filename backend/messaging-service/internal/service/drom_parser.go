package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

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

func inspectSessionCookies(jar http.CookieJar) ([]SessionCookie, bool, bool) {
	seenCookies := make(map[string]bool)
	var sessionCookies []SessionCookie
	hasRing := false
	hasAuthCookie := false

	for _, hostURL := range []string{"https://my.drom.ru", "https://baza.drom.ru", "https://drom.ru"} {
		u, _ := url.Parse(hostURL)
		for _, c := range jar.Cookies(u) {
			if !seenCookies[c.Name] {
				seenCookies[c.Name] = true
				sessionCookies = append(sessionCookies, SessionCookie{
					Name:  c.Name,
					Value: c.Value,
				})
			}
			if c.Name == "ring" || c.Name == "ring_session" {
				hasRing = true
			}
			if c.Name == "uid" || c.Name == "login" || c.Name == "boobs" {
				hasAuthCookie = true
			}
		}
	}
	return sessionCookies, hasAuthCookie, hasRing
}

func parseDromCookies(raw []byte) []SessionCookie {
	var session SessionData
	if err := json.Unmarshal(raw, &session); err == nil && len(session.Cookies) > 0 {
		return session.Cookies
	}

	var cookies []SessionCookie
	if err := json.Unmarshal(raw, &cookies); err == nil && len(cookies) > 0 {
		return cookies
	}

	return parseRawCookieHeader(string(raw))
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
