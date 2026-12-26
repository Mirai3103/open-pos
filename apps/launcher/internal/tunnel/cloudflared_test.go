package tunnel

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const testTunnelID = "11111111-2222-3333-4444-555555555555"

func encodeToken(raw string) string { return base64.StdEncoding.EncodeToString([]byte(raw)) }

func testToken() string {
	return encodeToken(`{"a":"acc","t":"` + testTunnelID + `","s":"c2VjcmV0"}`)
}

func testCredentials(t *testing.T) Credentials {
	t.Helper()
	c, err := DecodeToken(testToken())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func eventsIn(t *testing.T, fixture string) []Event {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	var out []Event
	for line := range strings.Lines(string(raw)) {
		if ev, ok := ClassifyLine(line); ok {
			out = append(out, ev)
		}
	}
	return out
}

func TestDecodeToken(t *testing.T) {
	c := testCredentials(t)
	if c != (Credentials{AccountTag: "acc", TunnelID: testTunnelID, TunnelSecret: "c2VjcmV0"}) {
		t.Fatalf("wrong credentials for %s", c.TunnelID)
	}

	raw := []byte(`{"a":"acc","t":"tid","s":">??>"}`)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		got, err := DecodeToken("  " + enc.EncodeToString(raw) + "\r\n")
		if err != nil || got.TunnelSecret != ">??>" {
			t.Errorf("encoding %v: secret=%q err=%v", enc, got.TunnelSecret, err)
		}
	}
}

func TestDecodeToken_Invalid(t *testing.T) {
	for _, tok := range []string{"", "không-phải-base64", encodeToken("{}"), encodeToken(`{"a":"x","t":"y"}`), encodeToken(`{"a":"","t":"y","s":"z"}`), encodeToken("rác")} {
		if _, err := DecodeToken(tok); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%q: err=%v", tok, err)
		}
	}
}

func TestCredentials_FormattingHidesSecret(t *testing.T) {
	c := testCredentials(t)
	if s := fmt.Sprintf("%v %+v %#v %s", c, c, c, &c); strings.Contains(s, "c2VjcmV0") || !strings.Contains(s, testTunnelID) {
		t.Fatalf("formatted=%s", s)
	}
}

func TestCredentialsJSON(t *testing.T) {
	raw, err := CredentialsJSON(testCredentials(t))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"AccountTag": "acc", "TunnelID": testTunnelID, "TunnelSecret": "c2VjcmV0"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestConfigYAML(t *testing.T) {
	c := testCredentials(t)
	want := "tunnel: '" + testTunnelID + "'\n" +
		"credentials-file: 'C:\\Quán ''A''\\credentials.json'\n" +
		"no-autoupdate: true\n" +
		"ingress:\n" +
		"  - service: http://127.0.0.1:8790\n"
	if got := ConfigYAML(c, `C:\Quán 'A'\credentials.json`, 8790); got != want {
		t.Fatalf("got:\n%s", got)
	}
	c.TunnelID = "x\ningress: [evil]"
	if got := ConfigYAML(c, "c.json", 1); strings.Count(got, "\n") != 5 {
		t.Fatalf("tunnel id must not add YAML lines:\n%s", got)
	}
}

func TestArgs(t *testing.T) {
	if got := NamedArgs(`C:\c.yml`); !reflect.DeepEqual(got, []string{"tunnel", "--config", `C:\c.yml`, "--loglevel", "info", "run"}) {
		t.Errorf("named=%q", got)
	}
	if got := QuickArgs(8790); !reflect.DeepEqual(got, []string{"tunnel", "--no-autoupdate", "--loglevel", "info", "--url", "http://127.0.0.1:8790"}) {
		t.Errorf("quick=%q", got)
	}
}

func TestClassify_Fixtures(t *testing.T) {
	wantQuick := []Event{{Kind: EventQuickURL, Text: "https://demo-words-here.trycloudflare.com"}, {Kind: EventRegistered, Conn: 0}}
	if got := eventsIn(t, "quick.log"); !reflect.DeepEqual(got, wantQuick) {
		t.Errorf("quick=%+v", got)
	}
	wantNamed := []Event{{Kind: EventRegistered, Conn: 0}, {Kind: EventRegistered, Conn: 1}, {Kind: EventRegistered, Conn: 2}, {Kind: EventRegistered, Conn: 3}}
	if got := eventsIn(t, "named-online.log"); !reflect.DeepEqual(got, wantNamed) {
		t.Errorf("named=%+v", got)
	}
	if got := eventsIn(t, "bad-token.log"); len(got) == 0 || got[0].Kind != EventFatal || !strings.Contains(got[0].Text, "Failed to get tunnel") {
		t.Errorf("bad token=%+v", got)
	}
	if got := eventsIn(t, "origin-down.log"); len(got) != 0 {
		t.Errorf("origin down is not a tunnel failure: %+v", got)
	}
}

func TestClassify_Lines(t *testing.T) {
	const ts = "2026-12-09T12:31:00Z "
	cases := []struct {
		line string
		kind EventKind
		conn int
		ok   bool
	}{
		{ts + `ERR Failed to dial a quic connection error="failed to dial to edge with quic: timeout: no recent network activity" connIndex=1`, EventTransient, 0, true},
		{ts + `INF Unregistered tunnel connection connIndex=2 event=0`, EventLost, 2, true},
		{ts + `ERR Connection terminated error="x" connIndex=3`, EventLost, 3, true},
		{ts + `ERR Request failed error="stream canceled" connIndex=0 dest=https://order.example.com/api/items/1429`, 0, 0, false},
		{ts + `ERR Something odd error="oops" dest=https://h/unauthorized/429`, 0, 0, false},
		{ts + `ERR Register tunnel error from server side error="Unauthorized: invalid tunnel secret" connIndex=0`, EventFatal, 0, true},
		{ts + `ERR failed to request quick Tunnel: 429 Too Many Requests`, EventFatal, 0, true},
		{ts + `ERR Failed to request quick Tunnel: Post "https://api.trycloudflare.com/tunnel": dial tcp: lookup api.trycloudflare.com: no such host`, EventFatal, 0, true},
		{ts + `INF precheck complete hard_fail=false`, 0, 0, false},
		{"", 0, 0, false},
	}
	for _, tc := range cases {
		ev, ok := ClassifyLine(tc.line)
		if ok != tc.ok || ev.Kind != tc.kind && tc.ok || ev.Conn != tc.conn {
			t.Errorf("%s\n got %+v ok=%v", tc.line, ev, ok)
		}
	}
}

func TestFriendlyError(t *testing.T) {
	cases := map[string]string{
		`error="Failed to get tunnel"`:        "Cloudflare từ chối token. Hãy kiểm tra token hoặc tạo lại tunnel.",
		`failed to request quick Tunnel: 429`: "Cloudflare chưa cấp được địa chỉ tạm. Sẽ thử lại.",
		`failed to dial to edge`:              "Không kết nối được tới Cloudflare. Kiểm tra Internet hoặc tường lửa cổng 7844 (UDP và TCP).",
		`something else`:                      "something else",
	}
	for raw, want := range cases {
		if got := FriendlyError(raw); got != want {
			t.Errorf("%s: %s", raw, got)
		}
	}
	if ErrInvalidToken.Error() != "Token Cloudflare Tunnel không hợp lệ." {
		t.Error(ErrInvalidToken)
	}
}
