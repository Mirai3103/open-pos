package sysnet

import (
	"fmt"
	"net/url"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// GenerateLocalAccessQR encodes only a clean staff-LAN URL (no credentials, query, or fragment).
func GenerateLocalAccessQR(rawURL string, size int) ([]byte, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("invalid LAN URL: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("LAN URL must use http:// or https:// with a host")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("Local Access QR must not carry credentials, query string, or fragment")
	}
	clean := strings.TrimRight(u.String(), "/")
	if size <= 0 {
		size = 256
	}
	return qrcode.Encode(clean, qrcode.Medium, size)
}
