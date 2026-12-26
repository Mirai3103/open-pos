package tunnel

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The text is shown to the user as is.
var ErrInvalidToken = errors.New("Token Cloudflare Tunnel không hợp lệ.")

// Credentials are decoded from the token printed by "cloudflared tunnel token".
type Credentials struct {
	AccountTag   string
	TunnelID     string
	TunnelSecret string
}

func (c Credentials) String() string   { return "Credentials{TunnelID:" + c.TunnelID + "}" }
func (c Credentials) GoString() string { return c.String() }

// DecodeToken reads base64 (standard or URL-safe, padded or not) JSON {"a","t","s"}.
func DecodeToken(token string) (Credentials, error) {
	token = strings.TrimSpace(token)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		raw, err := enc.DecodeString(token)
		if err != nil {
			continue
		}
		var v struct {
			A string `json:"a"`
			T string `json:"t"`
			S string `json:"s"`
		}
		if json.Unmarshal(raw, &v) != nil || v.A == "" || v.T == "" || v.S == "" {
			return Credentials{}, ErrInvalidToken
		}
		return Credentials{AccountTag: v.A, TunnelID: v.T, TunnelSecret: v.S}, nil
	}
	return Credentials{}, ErrInvalidToken
}

// CredentialsJSON uses the field names cloudflared reads.
func CredentialsJSON(c Credentials) ([]byte, error) {
	return json.Marshal(map[string]string{
		"AccountTag":   c.AccountTag,
		"TunnelID":     c.TunnelID,
		"TunnelSecret": c.TunnelSecret,
	})
}

// ConfigYAML routes every hostname to the gateway. It never holds the secret.
func ConfigYAML(c Credentials, credentialsPath string, gatewayPort int) string {
	return fmt.Sprintf("tunnel: %s\ncredentials-file: %s\nno-autoupdate: true\ningress:\n  - service: http://127.0.0.1:%d\n",
		yamlString(c.TunnelID), yamlString(credentialsPath), gatewayPort)
}

// yamlString single-quotes s so Windows paths and stray syntax stay data.
func yamlString(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ", "'", "''").Replace(s)
	return "'" + s + "'"
}

func NamedArgs(configPath string) []string {
	return []string{"tunnel", "--config", configPath, "--loglevel", "info", "run"}
}

func QuickArgs(gatewayPort int) []string {
	return []string{"tunnel", "--no-autoupdate", "--loglevel", "info", "--url", "http://127.0.0.1:" + strconv.Itoa(gatewayPort)}
}

type EventKind int

const (
	EventRegistered EventKind = iota + 1 // an edge connection is up
	EventLost                            // an edge connection dropped
	EventQuickURL                        // Text is the assigned temporary address
	EventFatal                           // Cloudflare refused the tunnel
	EventTransient                       // network trouble; cloudflared retries itself
)

type Event struct {
	Kind EventKind
	Conn int
	Text string
}

const (
	msgTokenRefused = "Cloudflare từ chối token. Hãy kiểm tra token hoặc tạo lại tunnel."
	msgQuickRefused = "Cloudflare chưa cấp được địa chỉ tạm. Sẽ thử lại."
	msgNoNetwork    = "Không kết nối được tới Cloudflare. Kiểm tra Internet hoặc tường lửa cổng 7844 (UDP và TCP)."
	originDown      = "unable to reach the origin service"
)

var (
	quickURLRe    = regexp.MustCompile(`(?i)https://([a-z0-9-]+)\.trycloudflare\.com`)
	connIndexRe   = regexp.MustCompile(`connIndex=(\d+)`)
	levelRe       = regexp.MustCompile(`\s(ERR|FTL|WRN)\s(.*)`)
	quotedErrorRe = regexp.MustCompile(`error="((?:[^"\\]|\\.)*)"`)

	tokenRefusedMarkers = []string{"failed to get tunnel", "unauthorized", "invalid tunnel secret"}
	quickRefusedMarkers = []string{"failed to request quick tunnel", "too many requests"}
	networkMarkers      = []string{"failed to dial", "i/o timeout", "connection refused", "no such host", "timeout"}
)

func containsAny(s string, markers []string) bool {
	for _, m := range markers {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

// ClassifyLine recognises the cloudflared log lines that change tunnel state.
func ClassifyLine(line string) (Event, bool) {
	line = strings.TrimSpace(line)
	lower := strings.ToLower(line)
	// The POS server being down does not mean the tunnel is.
	if strings.Contains(lower, originDown) {
		return Event{}, false
	}
	level := levelRe.FindStringSubmatch(line)
	if level == nil {
		// api.trycloudflare.com issues addresses; it is not one.
		if m := quickURLRe.FindStringSubmatch(line); m != nil && !strings.EqualFold(m[1], "api") {
			return Event{Kind: EventQuickURL, Text: m[0]}, true
		}
	}
	switch {
	case strings.Contains(lower, "unregistered tunnel connection"),
		strings.Contains(lower, "connection terminated"),
		strings.Contains(lower, "serve tunnel error"):
		return Event{Kind: EventLost, Conn: connIndex(line)}, true
	case strings.Contains(lower, "registered tunnel connection"):
		return Event{Kind: EventRegistered, Conn: connIndex(line)}, true
	}
	// A visitor's failed request says nothing about the tunnel.
	if level == nil || strings.HasPrefix(level[2], "Request failed") {
		return Event{}, false
	}
	text := errorText(level[2])
	if level[1] != "WRN" && (containsAny(text, tokenRefusedMarkers) || containsAny(text, quickRefusedMarkers)) {
		return Event{Kind: EventFatal, Text: line}, true
	}
	if level[1] != "FTL" && containsAny(text, networkMarkers) {
		return Event{Kind: EventTransient, Text: line}, true
	}
	return Event{}, false
}

// errorText keeps the message and the error="..." value, dropping other
// key=value fields such as dest= whose content comes from visitors.
func errorText(rest string) string {
	var words []string
	for _, w := range strings.Fields(rest) {
		if !strings.Contains(w, "=") {
			words = append(words, w)
		}
	}
	if m := quotedErrorRe.FindStringSubmatch(rest); m != nil {
		words = append(words, m[1])
	}
	return strings.ToLower(strings.Join(words, " "))
}

func connIndex(line string) int {
	if m := connIndexRe.FindStringSubmatch(line); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// FriendlyError turns a cloudflared error line into advice for the user.
func FriendlyError(raw string) string {
	lower := strings.ToLower(raw)
	switch {
	case containsAny(lower, tokenRefusedMarkers):
		return msgTokenRefused
	case containsAny(lower, quickRefusedMarkers):
		return msgQuickRefused
	case containsAny(lower, networkMarkers):
		return msgNoNetwork
	default:
		return raw
	}
}
