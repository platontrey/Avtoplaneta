package drom

import (
	"encoding/json"
	"net/url"
	"strings"

	fhttp "github.com/bogdanfinn/fhttp"
)

func inspectSessionCookies(jar fhttp.CookieJar) ([]SessionCookie, bool, bool) {
	return inspectSessionCookiesForURL(jar)
}

func inspectSessionCookiesForURL(jar fhttp.CookieJar, extraURLs ...string) ([]SessionCookie, bool, bool) {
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

func parseCookies(raw []byte) []SessionCookie {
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

	if strings.Contains(normalized, `^"`) {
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
