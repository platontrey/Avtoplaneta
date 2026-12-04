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
	Method       string
	ActionURL    string
	CodeField    string
	HiddenFields map[string]string
}

type phoneChallengeForm struct {
	Method          string
	ActionURL       string
	PhoneField      string
	HiddenFields    map[string]string
	NeedsPhoneInput bool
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

func countPhoneDigits(trimmed string) (int, bool) {
	if trimmed == "" {
		return 0, false
	}

	digits := 0
	for _, r := range trimmed {
		switch {
		case unicode.IsDigit(r):
			digits++
		case r == '+' || r == ' ' || r == '-' || r == '(' || r == ')':
		default:
			return 0, false
		}
	}
	return digits, true
}

// IsPhoneLogin проверяет, является ли введённый логин телефонным номером.
func IsPhoneLogin(raw string) bool {
	digits, ok := countPhoneDigits(strings.TrimSpace(raw))
	return ok && digits >= 10
}

func normalizeLogin(raw string) string {
	trimmed := strings.TrimSpace(raw)
	digits, ok := countPhoneDigits(trimmed)
	if !ok || digits < 7 {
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

func resolveFormMethod(form *goquery.Selection) string {
	if form != nil && form.Length() > 0 {
		method := strings.ToUpper(strings.TrimSpace(form.AttrOr("method", "")))
		if method == "GET" {
			return "GET"
		}
	}
	return "POST"
}

func resolveFormAction(baseURL *url.URL, form *goquery.Selection) string {
	actionURL := ""
	if baseURL != nil {
		actionURL = baseURL.String()
	}
	if form != nil && form.Length() > 0 {
		if rawAction, exists := form.Attr("action"); exists && strings.TrimSpace(rawAction) != "" {
			rawAction = strings.TrimSpace(rawAction)
			if baseURL != nil {
				if parsedAction, err := url.Parse(rawAction); err == nil {
					return baseURL.ResolveReference(parsedAction).String()
				}
			}
			return rawAction
		}
	}
	return actionURL
}

func collectFormHiddenFields(doc *goquery.Document, form *goquery.Selection) map[string]string {
	fields := make(map[string]string)
	scope := form
	if scope == nil || scope.Length() == 0 {
		scope = doc.Selection
	}
	scope.Find("input[type='hidden']").Each(func(_ int, sel *goquery.Selection) {
		name := strings.TrimSpace(sel.AttrOr("name", ""))
		if name != "" {
			fields[name] = sel.AttrOr("value", "")
		}
	})
	scope.Find("input[type='radio']:checked").Each(func(_ int, sel *goquery.Selection) {
		name := strings.TrimSpace(sel.AttrOr("name", ""))
		if name != "" {
			fields[name] = sel.AttrOr("value", "")
		}
	})
	scope.Find("select").Each(func(_ int, sel *goquery.Selection) {
		name := strings.TrimSpace(sel.AttrOr("name", ""))
		if name == "" {
			return
		}
		opt := sel.Find("option[selected]").First()
		if opt.Length() == 0 {
			opt = sel.Find("option").First()
		}
		if opt.Length() > 0 {
			fields[name] = opt.AttrOr("value", opt.Text())
		}
	})
	return fields
}

func findFormForSelection(doc *goquery.Document, sel *goquery.Selection) *goquery.Selection {
	if sel != nil && sel.Length() > 0 {
		if form := sel.Closest("form"); form.Length() > 0 {
			return form
		}
	}
	return doc.Find("form").First()
}

func extractCodeForm(baseURL *url.URL, doc *goquery.Document, bodyStr string) (*challengeForm, bool) {
	if doc == nil {
		return nil, false
	}

	codeInput := doc.Find(strings.Join([]string{
		"input[name='code']",
		"input[name='smsCode']",
		"input[name='sms_code']",
		"input[name='confirmCode']",
		"input[name='confirm_code']",
		"input[name='confirmationCode']",
		"input[name='confirmation_code']",
		"input[name='verification_code']",
		"input[name='approveCode']",
		"input[name='approve_code']",
		"input[name='verifyCode']",
		"input[name='verify_code']",
		"input[name='authCode']",
		"input[name='auth_code']",
		"input[name='twoFactorCode']",
		"input[name='phoneCode']",
		"input[name='checkCode']",
		"input[name='oneTimeCode']",
		"input[name='pin']",
		"input[name='otp']",
		"input[name='sms']",
		"input[autocomplete='one-time-code']",
		"input[inputmode='numeric']",
		"#code",
		"#approveCode",
		"#approve_code",
		".code-input",
	}, ", ")).First()

	if codeInput.Length() == 0 {
		lower := strings.ToLower(bodyStr)
		hasConfirmPhrase := strings.Contains(lower, "код подтверждения") ||
			strings.Contains(lower, "код из sms") ||
			strings.Contains(lower, "код из смс") ||
			strings.Contains(lower, "код по sms") ||
			strings.Contains(lower, "код по смс") ||
			strings.Contains(lower, "подтверждение входа") ||
			strings.Contains(lower, "подтвердите вход") ||
			strings.Contains(lower, "код в telegram") ||
			strings.Contains(lower, "код в телеграм") ||
			strings.Contains(lower, "код из сообщения") ||
			strings.Contains(lower, "последние 4 цифры") ||
			strings.Contains(lower, "последние цифры") ||
			strings.Contains(lower, "введите 4 цифры") ||
			strings.Contains(lower, "входящего номера") ||
			strings.Contains(lower, "входящего вызова") ||
			strings.Contains(lower, "отправлен на номер") ||
			strings.Contains(lower, "отправили код") ||
			strings.Contains(lower, "отправлен код") ||
			strings.Contains(lower, "отправили смс") ||
			strings.Contains(lower, "отправлено смс") ||
			strings.Contains(lower, "введите код") ||
			strings.Contains(lower, "approve-code") ||
			strings.Contains(lower, "sign-form__phone")
		if !hasConfirmPhrase {
			return nil, false
		}
		doc.Find("form").EachWithBreak(func(_ int, form *goquery.Selection) bool {
			if form.Find("input[name='password']:not([disabled]), input[name='g-recaptcha-response']").Length() > 0 {
				return true
			}
			form.Find("input").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
				inputType := strings.ToLower(strings.TrimSpace(sel.AttrOr("type", "text")))
				name := strings.TrimSpace(sel.AttrOr("name", ""))
				lowerName := strings.ToLower(name)
				if name == "" || lowerName == "sign" || lowerName == "password" || lowerName == "csrftoken" ||
					lowerName == "phone" || lowerName == "phonenumber" || lowerName == "phone_number" || lowerName == "tel" || lowerName == "mobile" {
					return true
				}
				if inputType == "text" || inputType == "tel" || inputType == "number" || inputType == "" {
					codeInput = sel
					return false
				}
				return true
			})
			return codeInput.Length() == 0
		})
		if codeInput.Length() == 0 {
			return nil, false
		}
	}

	form := findFormForSelection(doc, codeInput)
	codeField := strings.TrimSpace(codeInput.AttrOr("name", ""))
	if codeField == "" {
		codeField = "code"
	}

	return &challengeForm{
		Method:       resolveFormMethod(form),
		ActionURL:    resolveFormAction(baseURL, form),
		CodeField:    codeField,
		HiddenFields: collectFormHiddenFields(doc, form),
	}, true
}

func isPhoneMethodHint(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "sms") ||
		strings.Contains(lower, "смс") ||
		strings.Contains(lower, "phone") ||
		strings.Contains(lower, "телефон") ||
		strings.Contains(lower, "номер") ||
		strings.Contains(lower, "call") ||
		strings.Contains(lower, "звон")
}

func selectPhoneMethodRadio(doc *goquery.Document, scope *goquery.Selection, fields map[string]string) bool {
	selected := false
	scope.Find("input[type='radio']").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
		name := strings.TrimSpace(sel.AttrOr("name", ""))
		val := strings.TrimSpace(sel.AttrOr("value", ""))
		if name == "" || val == "reg" || val == "sign" {
			return true
		}

		labelText := ""
		if id := strings.TrimSpace(sel.AttrOr("id", "")); id != "" {
			labelText = doc.Find("label[for='" + id + "']").Text()
		}
		if labelText == "" {
			labelText = sel.Parent().Text()
		}
		if isPhoneMethodHint(val) || isPhoneMethodHint(labelText) {
			fields[name] = val
			selected = true
			return false
		}
		return true
	})
	return selected
}

func extractPhoneChallengeForm(baseURL *url.URL, doc *goquery.Document, bodyStr string) (*phoneChallengeForm, bool) {
	if doc == nil {
		return nil, false
	}

	phoneInput := doc.Find(strings.Join([]string{
		"input[name='phone']:not([type='hidden'])",
		"input[name='phoneNumber']:not([type='hidden'])",
		"input[name='phone_number']:not([type='hidden'])",
		"input[name='tel']:not([type='hidden'])",
		"input[name='mobile']:not([type='hidden'])",
		"input[type='tel']",
		"#phone:not([type='hidden'])",
	}, ", ")).First()
	lowerBody := strings.ToLower(bodyStr)
	hasPhonePrompt := strings.Contains(lowerBody, "номер телефона") ||
		strings.Contains(lowerBody, "подтвердите номер") ||
		strings.Contains(lowerBody, "подтверждения по телефону") ||
		strings.Contains(lowerBody, "подтверждение по телефону") ||
		strings.Contains(lowerBody, "введите телефон") ||
		strings.Contains(lowerBody, "укажите телефон") ||
		strings.Contains(lowerBody, "привязанный телефон")

	if phoneInput.Length() == 0 && hasPhonePrompt {
		doc.Find("form input").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
			inputType := strings.ToLower(strings.TrimSpace(sel.AttrOr("type", "text")))
			name := strings.TrimSpace(sel.AttrOr("name", ""))
			lowerName := strings.ToLower(name)
			if name == "" || lowerName == "sign" || lowerName == "password" || lowerName == "csrftoken" || lowerName == "code" {
				return true
			}
			if inputType == "text" || inputType == "tel" || inputType == "" {
				phoneInput = sel
				return false
			}
			return true
		})
	}

	if phoneInput.Length() > 0 {
		form := findFormForSelection(doc, phoneInput)
		phoneField := strings.TrimSpace(phoneInput.AttrOr("name", ""))
		if phoneField == "" {
			phoneField = "phone"
		}
		// Не путать с основной формой входа /sign (где есть #password).
		if form.Find("input[name='password']").Length() > 0 && phoneField == "sign" {
			return nil, false
		}
		fields := collectFormHiddenFields(doc, form)
		selectPhoneMethodRadio(doc, form, fields)
		return &phoneChallengeForm{
			Method:          resolveFormMethod(form),
			ActionURL:       resolveFormAction(baseURL, form),
			PhoneField:      phoneField,
			HiddenFields:    fields,
			NeedsPhoneInput: true,
		}, true
	}

	// Вариант 2: форма выбора способа 2FA (например, кнопка/радиокнопка «Получить код по SMS / телефону» без поля ввода номера).
	var matchedForm *goquery.Selection
	var matchedFields map[string]string
	doc.Find("form").EachWithBreak(func(_ int, form *goquery.Selection) bool {
		if form.Find("input[name='password']:not([disabled]), input[name='g-recaptcha-response']").Length() > 0 {
			return true
		}
		fields := collectFormHiddenFields(doc, form)
		if selectPhoneMethodRadio(doc, form, fields) {
			matchedForm = form
			matchedFields = fields
			return false
		}
		submitBtns := form.Find("button:not([type='button']):not([type='reset']), input[type='submit']")
		var btnParts []string
		submitBtns.Each(func(_ int, btn *goquery.Selection) {
			if txt := strings.TrimSpace(btn.Text()); txt != "" {
				btnParts = append(btnParts, txt)
			}
			if val := strings.TrimSpace(btn.AttrOr("value", "")); val != "" {
				btnParts = append(btnParts, val)
			}
		})
		btnText := strings.ToLower(strings.Join(btnParts, " "))
		wantsCodeBtn := strings.Contains(btnText, "получить код") ||
			strings.Contains(btnText, "отправить код") ||
			strings.Contains(btnText, "выслать код") ||
			strings.Contains(btnText, "получить смс") ||
			strings.Contains(btnText, "отправить смс") ||
			strings.Contains(btnText, "выслать смс") ||
			strings.Contains(btnText, "смс-код")
		genericContinueWithHint := (strings.Contains(btnText, "подтвердить") || strings.Contains(btnText, "продолжить") || strings.Contains(btnText, "далее")) &&
			isPhoneMethodHint(form.Text()+" "+lowerBody)
		if wantsCodeBtn || genericContinueWithHint || (isPhoneMethodHint(form.Text()) && isPhoneMethodHint(btnText)) {
			submitBtns.Filter("[name]").First().Each(func(_ int, btn *goquery.Selection) {
				if name := strings.TrimSpace(btn.AttrOr("name", "")); name != "" {
					fields[name] = btn.AttrOr("value", "1")
				}
			})
			matchedForm = form
			matchedFields = fields
			return false
		}
		return true
	})

	if matchedForm != nil {
		return &phoneChallengeForm{
			Method:          resolveFormMethod(matchedForm),
			ActionURL:       resolveFormAction(baseURL, matchedForm),
			HiddenFields:    matchedFields,
			NeedsPhoneInput: false,
		}, true
	}

	return nil, false
}

func extractSMSFallbackLink(baseURL *url.URL, doc *goquery.Document) (string, bool) {
	if doc == nil {
		return "", false
	}

	var targetURL string
	doc.Find(".sign-sms-fallback a, a.sign-sms-fallback, .signFormOuter a[href], form a[href], a[href*='/sign']").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
		href := strings.TrimSpace(sel.AttrOr("href", ""))
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(strings.ToLower(href), "javascript:") {
			return true
		}
		lowerHref := strings.ToLower(href)
		if strings.Contains(lowerHref, "/sign/recover") || strings.Contains(lowerHref, "/help/") || strings.Contains(lowerHref, "/about/") {
			return true
		}
		txt := strings.ToLower(strings.TrimSpace(sel.Text()))
		if sel.Closest(".sign-sms-fallback").Length() > 0 || sel.HasClass("sign-sms-fallback") ||
			strings.Contains(txt, "смс") || strings.Contains(txt, "sms") ||
			strings.Contains(txt, "телефон") || strings.Contains(txt, "по номеру") ||
			strings.Contains(txt, "получить код") || strings.Contains(txt, "отправить код") ||
			strings.Contains(lowerHref, "sms") || strings.Contains(lowerHref, "approve") || strings.Contains(lowerHref, "confirm") {
			if baseURL != nil {
				if parsed, err := url.Parse(href); err == nil {
					targetURL = baseURL.ResolveReference(parsed).String()
					return false
				}
			}
			targetURL = href
			return false
		}
		return true
	})
	return targetURL, targetURL != ""
}

func describeAuthHTML(doc *goquery.Document) (title string, actions, inputs, buttons, links []string, snippet string) {
	if doc == nil {
		return "", nil, nil, nil, nil, ""
	}
	title = strings.TrimSpace(doc.Find("title").First().Text())
	doc.Find("form").Each(func(_ int, form *goquery.Selection) {
		actions = append(actions, strings.TrimSpace(form.AttrOr("action", "")))
	})
	doc.Find("form input").Each(func(_ int, sel *goquery.Selection) {
		name := strings.TrimSpace(sel.AttrOr("name", ""))
		typ := strings.TrimSpace(sel.AttrOr("type", "text"))
		if name != "" {
			inputs = append(inputs, name+":"+typ)
		}
	})
	doc.Find("form button, form input[type='submit'], .sign-sms-fallback a").Each(func(_ int, sel *goquery.Selection) {
		txt := strings.TrimSpace(sel.Text())
		if txt == "" {
			txt = strings.TrimSpace(sel.AttrOr("value", ""))
		}
		if txt != "" {
			buttons = append(buttons, txt)
		}
	})
	doc.Find(".signFormOuter a[href], form a[href], a[href*='/sign'], a[href*='sms'], a[href*='approve']").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
		if len(links) >= 10 {
			return false
		}
		href := strings.TrimSpace(sel.AttrOr("href", ""))
		txt := strings.Join(strings.Fields(sel.Text()), " ")
		if href != "" {
			links = append(links, href+"|"+txt)
		}
		return true
	})
	textScope := doc.Find(".signFormOuter").First()
	if textScope.Length() == 0 {
		textScope = doc.Find("body").First()
	}
	collapsed := strings.Join(strings.Fields(textScope.Text()), " ")
	runes := []rune(collapsed)
	if len(runes) > 350 {
		collapsed = string(runes[:350]) + "..."
	}
	snippet = collapsed
	return title, actions, inputs, buttons, links, snippet
}
