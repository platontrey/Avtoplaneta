package drom

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	fhttp "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"

	"messaging-service/internal/domain"
)

func TestParseBriefHTML(t *testing.T) {
	snippet := `<div class="dialog-brief "
	 data-dialog-id="1771417825"
	 data-interlocutor="AVKMotors777"
>
	<div class="dialog-brief__image " style="background-image: url(https://static.baza.drom.ru/v/1731923827174_thumbnail120)">
			</div>
	<div class="dialog-brief__accessory">
		<div class="dialog-brief__meta">
						<i class="bzr-dialog__message-check" data-role="message-check"
			   data-state="read" title="Прочитано адресатом">&nbsp;</i>
						<span class="bzr-dialog__message-dt">21.12.25</span>
		</div>
	</div>
	<div class="dialog-brief__body">
		<div class="dialog-brief__latest_msg auto-shy">Извините, что отвлекаю вас, я тестирую свой сайт. Делаю тест чата Drom внутри моего сайта.</div>
					<div class="dialog-brief__interlocutor">AVKMotors777</div>
					</div>
	<div class="clear"></div>
</div>`

	var dialog domain.DromDialog
	parseBriefHTML(snippet, &dialog)

	expectedPhoto := "https://static.baza.drom.ru/v/1731923827174_thumbnail120"
	if dialog.PartPhotoURL != expectedPhoto {
		t.Errorf("expected photo %q, got %q", expectedPhoto, dialog.PartPhotoURL)
	}

	if dialog.LastMessage == nil || *dialog.LastMessage != "Извините, что отвлекаю вас, я тестирую свой сайт. Делаю тест чата Drom внутри моего сайта." {
		t.Errorf("unexpected last message: %v", dialog.LastMessage)
	}

	if dialog.LastMessageAt != "21.12.25" {
		t.Errorf("expected date 21.12.25, got %q", dialog.LastMessageAt)
	}
}

func TestParseDromHeaderHTML(t *testing.T) {
	headerHTML := `<div class="bzr-dialog-header__title">
	<h2 class="bzr-dialog-header__main-title">
<span class="userNick auto-shy ">
	<a href="https://baza.drom.ru/user/AVKMotors777/" rel="nofollow">AVKMotors777</a>
</span>
<nobr>
	<span class="userRating">
		<a rel="nofollow" href="https://baza.drom.ru/user/AVKMotors777/feedbacks?role=participant" class="ratingPositive">+118</a>
	</span>
</nobr>
	<span data-role="last-seen" class="bzr-dialog__user-meta">был(а) 01:43</span>
	</h2>
	<h3 class="bzr-dialog-header__sub-title">
		14 900 р.&nbsp;&bull;&nbsp;
		<a href="https://baza.drom.ru/kaliningrad/sell_spare_parts/shlejf-podrulevoj-toyota-lc-200-ls460-ls600-lx460-570-10-original-100-124415867.html">Шлейф подрулевой Toyota LC 200/LS460/LS600/LX460/570 10- Оригинал 100%</a>
	</h3>
</div>`

	var dialog domain.DromDialog
	parseHeaderHTML(headerHTML, &dialog)

	if dialog.Interlocutor != "AVKMotors777" {
		t.Errorf("expected interlocutor AVKMotors777, got %q", dialog.Interlocutor)
	}
	if dialog.UserRating != "+118" {
		t.Errorf("expected user rating +118, got %q", dialog.UserRating)
	}
	if dialog.UserStatus != "был(а) 01:43" {
		t.Errorf("expected user status 'был(а) 01:43', got %q", dialog.UserStatus)
	}
	if dialog.PartTitle != "Шлейф подрулевой Toyota LC 200/LS460/LS600/LX460/570 10- Оригинал 100%" {
		t.Errorf("expected part title %q, got %q", "Шлейф подрулевой Toyota LC 200/LS460/LS600/LX460/570 10- Оригинал 100%", dialog.PartTitle)
	}
	if dialog.PartPrice != "14 900 р." {
		t.Errorf("expected part price '14 900 р.', got %q", dialog.PartPrice)
	}
	expectedURL := "https://baza.drom.ru/kaliningrad/sell_spare_parts/shlejf-podrulevoj-toyota-lc-200-ls460-ls600-lx460-570-10-original-100-124415867.html"
	if dialog.PartURL != expectedURL {
		t.Errorf("expected part URL %q, got %q", expectedURL, dialog.PartURL)
	}
	if dialog.BulletinID != "124415867" {
		t.Errorf("expected bulletin ID '124415867', got %q", dialog.BulletinID)
	}
}

func TestExtractDromMessagesFromHTML(t *testing.T) {
	dialogHTML := `<div class="bzr-dialog">
	<div class="bzr-dialog__msg-container" data-message-id="msg_1">
		<div class="bzr-dialog__message bzr-dialog__message_out">
			<div class="bzr-dialog__message-body">
				<div class="bzr-dialog__text">Здравствуйте, есть в наличии?</div>
				<div class="bzr-dialog__message-meta">
					<span class="bzr-dialog__message-dt">10:00</span>
					<i class="bzr-dialog__message-check" data-role="message-check" data-state="read">&nbsp;</i>
				</div>
			</div>
		</div>
	</div>
	<div class="bzr-dialog__msg-container" data-message-id="msg_2">
		<div class="bzr-dialog__message bzr-dialog__message_in">
			<div class="bzr-dialog__message-body">
				<div class="bzr-dialog__text">Да, в наличии на складе</div>
				<div class="bzr-dialog__message-meta">
					<span class="bzr-dialog__message-dt">10:05</span>
				</div>
			</div>
		</div>
	</div>
</div>`

	messages := extractMessagesFromHTML(context.Background(), dialogHTML, "Продавец")
	if len(messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(messages))
	}

	if messages[0].MessageID != "msg_1" || messages[0].Author != "Я" || messages[0].Direction != "outgoing" || !messages[0].IsRead {
		t.Errorf("unexpected message 0: %+v", messages[0])
	}
	if messages[1].MessageID != "msg_2" || messages[1].Author != "Продавец" || messages[1].Direction != "incoming" {
		t.Errorf("unexpected message 1: %+v", messages[1])
	}
}

func TestExtractCSRFToken(t *testing.T) {
	htmlSample := `<div><input  name="csrfToken" type="hidden" value="6b15974b5f08024685c798784a70e4a6" id="csrfToken"/></div>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlSample))
	if err != nil {
		t.Fatalf("failed to parse html: %v", err)
	}
	val := extractCSRFTokenFromBody([]byte(htmlSample), doc)
	if val != "6b15974b5f08024685c798784a70e4a6" {
		t.Errorf("expected csrf token 6b15974b5f08024685c798784a70e4a6, got %q", val)
	}
}

func TestParseDromLoginErrors(t *testing.T) {
	fieldErrorHTML := `<div class="control" data-name="password">
		<label for="password" class="formError">Пароль</label>
		<div class='comment formError controlErrors' id='password_errors'><div>Данные для входа неверны</div></div>
	</div>`
	doc1, _ := goquery.NewDocumentFromReader(strings.NewReader(fieldErrorHTML))
	errMsg := strings.TrimSpace(doc1.Find("#sign_errors, #password_errors, .formError.controlErrors").First().Text())
	if errMsg != "Данные для входа неверны" {
		t.Errorf("expected 'Данные для входа неверны', got %q", errMsg)
	}

	bannerHTML := `<div class="notification-banner notification-banner_alert infoExists sign-form-banner">
		<div class="notification-banner__title-l">Пользователь не найден</div>
		<div class="notification-banner__content">Мы не нашли пользователя с такими логином</div>
	</div>`
	doc2, _ := goquery.NewDocumentFromReader(strings.NewReader(bannerHTML))
	title := strings.TrimSpace(doc2.Find(".notification-banner__title-l").First().Text())
	desc := strings.TrimSpace(doc2.Find(".notification-banner__content").First().Text())
	if title != "Пользователь не найден" || desc != "Мы не нашли пользователя с такими логином" {
		t.Errorf("unexpected banner extraction: title=%q, desc=%q", title, desc)
	}
}

func TestDetectDromCaptchaPage(t *testing.T) {
	captchaHTML := `<form method="POST" action="/verify">
		<input type="hidden" name="s" value="abc"/>
		<input type="hidden" name="t" value="123"/>
		<input type="hidden" name="g-recaptcha-response" value=""/>
		<button id="send-button">Отправить</button>
	</form>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(captchaHTML))
	if err != nil {
		t.Fatalf("failed to parse html: %v", err)
	}
	if !isCaptchaChallenge(nil, captchaHTML, doc) {
		t.Errorf("expected to detect captcha form")
	}
}

func TestNormalizeLogin(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "phone with dashes and spaces", input: " +7 (999) 123-45-67 ", expected: "+79991234567"},
		{name: "phone 8 without plus", input: "8 913 800-00-00", expected: "89138000000"},
		{name: "login with hyphen", input: " avto-planeta ", expected: "avto-planeta"},
		{name: "email with hyphen", input: "info-sales@avtoplaneta70.ru", expected: "info-sales@avtoplaneta70.ru"},
		{name: "short alphanumeric", input: "ab-12", expected: "ab-12"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeLogin(tc.input)
			if got != tc.expected {
				t.Errorf("normalizeLogin(%q) = %q, want %q", tc.input, got, tc.expected)
			}
		})
	}
}

func TestEncodeFormValuesCP1251(t *testing.T) {
	vals := url.Values{}
	vals.Set("sign", "Автопланета")
	vals.Set("password", " Пароль 123 ")
	vals.Set("radio", "sign")

	encoded := encodeFormValuesCP1251(vals)
	if !strings.Contains(encoded, "sign=%C0%E2%F2%EE%EF%EB%E0%ED%E5%F2%E0") {
		t.Errorf("expected CP1251 encoded Cyrillic login, got %q", encoded)
	}
	if !strings.Contains(encoded, "password=+%CF%E0%F0%EE%EB%FC+123+") {
		t.Errorf("expected CP1251 encoded password preserving spaces, got %q", encoded)
	}
}

func TestInspectSessionCookies_IgnoresAnonymousRing(t *testing.T) {
	jar := tls_client.NewCookieJar()
	u, _ := url.Parse("https://my.drom.ru")
	jar.SetCookies(u, []*fhttp.Cookie{
		{Name: "ring", Value: "anon-ring"},
		{Name: "ring_session", Value: "anon-session"},
	})

	cookies, hasAuth, hasRing := inspectSessionCookies(jar)
	if !hasRing {
		t.Errorf("expected hasRing=true")
	}
	if hasAuth {
		t.Errorf("expected hasAuth=false for anonymous ring cookies")
	}
	if len(cookies) != 2 {
		t.Errorf("expected 2 cookies, got %d", len(cookies))
	}

	jar.SetCookies(u, []*fhttp.Cookie{
		{Name: "uid", Value: "123456"},
		{Name: "login", Value: "seller"},
	})
	_, hasAuthAfter, _ := inspectSessionCookies(jar)
	if !hasAuthAfter {
		t.Errorf("expected hasAuth=true when uid/login cookies are set")
	}
}

func TestParseCookies_CopyAsCurlBash(t *testing.T) {
	curlCmd := `curl 'https://my.drom.ru/personal/messaging/inbox-list?ajax=1' \
  -H 'accept: application/json' \
  -H 'cookie: ring=abc123; uid=987654; login=avto-planeta; ring_session=1.2.3' \
  -H 'user-agent: Mozilla/5.0'`

	cookies := parseCookies([]byte(curlCmd))
	if len(cookies) != 4 {
		t.Fatalf("expected 4 cookies, got %d: %+v", len(cookies), cookies)
	}
	expected := map[string]string{
		"ring":         "abc123",
		"uid":          "987654",
		"login":        "avto-planeta",
		"ring_session": "1.2.3",
	}
	for _, c := range cookies {
		if want, ok := expected[c.Name]; !ok || c.Value != want {
			t.Errorf("unexpected cookie %+v", c)
		}
	}
}

func TestParseCookies_CopyAsCurlShortFlag(t *testing.T) {
	curlCmd := `curl 'https://my.drom.ru/' -b 'ring=abc; uid=123'`
	cookies := parseCookies([]byte(curlCmd))
	if len(cookies) != 2 {
		t.Fatalf("expected 2 cookies, got %d: %+v", len(cookies), cookies)
	}
	if cookies[0].Name != "ring" || cookies[0].Value != "abc" || cookies[1].Name != "uid" || cookies[1].Value != "123" {
		t.Errorf("unexpected cookies: %+v", cookies)
	}
}

func TestParseCookies_CopyAsCurlCmd(t *testing.T) {
	curlCmd := "curl ^\"https://my.drom.ru/personal^\" ^\r\n  -H ^\"cookie: ring=cmdring; uid=555; boobs=secret^\" ^\r\n  -H ^\"user-agent: Chrome^\""
	cookies := parseCookies([]byte(curlCmd))
	if len(cookies) != 3 {
		t.Fatalf("expected 3 cookies, got %d: %+v", len(cookies), cookies)
	}
	if cookies[1].Name != "uid" || cookies[1].Value != "555" || cookies[2].Name != "boobs" || cookies[2].Value != "secret" {
		t.Errorf("unexpected cmd cookies: %+v", cookies)
	}
}

func TestParseCookies_CookieEditorJSONArray(t *testing.T) {
	raw := `[{"name":"ring","value":"a","domain":".drom.ru"},{"name":"uid","value":"99","httpOnly":true}]`
	cookies := parseCookies([]byte(raw))
	if len(cookies) != 2 {
		t.Fatalf("expected 2 cookies, got %d: %+v", len(cookies), cookies)
	}
	if cookies[0].Name != "ring" || cookies[0].Value != "a" || cookies[1].Name != "uid" || cookies[1].Value != "99" {
		t.Errorf("unexpected json array cookies: %+v", cookies)
	}
}

func TestParseCookies_NetscapeCookiesTxt(t *testing.T) {
	raw := strings.Join([]string{
		"# Netscape HTTP Cookie File",
		".drom.ru\tTRUE\t/\tTRUE\t1800000000\tring\tring-val",
		"#HttpOnly_.drom.ru\tTRUE\t/\tTRUE\t0\tboobs\txyz",
		".example.com\tTRUE\t/\tFALSE\t0\tother\tignored",
	}, "\n")
	cookies := parseCookies([]byte(raw))
	if len(cookies) != 2 {
		t.Fatalf("expected 2 drom cookies, got %d: %+v", len(cookies), cookies)
	}
	if cookies[0].Name != "ring" || cookies[0].Value != "ring-val" || cookies[1].Name != "boobs" || cookies[1].Value != "xyz" {
		t.Errorf("unexpected netscape cookies: %+v", cookies)
	}
}

func TestParseCookies_DeduplicatesAndSkipsAttributes(t *testing.T) {
	raw := "Cookie: ring=old; Path=/; Domain=.drom.ru; SameSite=None; uid=42; ring=new"
	cookies := parseCookies([]byte(raw))
	if len(cookies) != 2 {
		t.Fatalf("expected 2 deduplicated cookies, got %d: %+v", len(cookies), cookies)
	}
	if cookies[0].Name != "ring" || cookies[0].Value != "new" {
		t.Errorf("expected latest value for ring, got %+v", cookies[0])
	}
	if cookies[1].Name != "uid" || cookies[1].Value != "42" {
		t.Errorf("expected uid=42, got %+v", cookies[1])
	}
}

func TestIsPhoneLogin(t *testing.T) {
	if !IsPhoneLogin("+7 (999) 111-22-33") {
		t.Errorf("expected +7 (999) 111-22-33 to be phone")
	}
	if !IsPhoneLogin("89138000000") {
		t.Errorf("expected 89138000000 to be phone")
	}
	if IsPhoneLogin("avto-planeta") {
		t.Errorf("expected avto-planeta not to be phone")
	}
	if IsPhoneLogin("123456") {
		t.Errorf("expected short numeric login not to be phone")
	}
}
