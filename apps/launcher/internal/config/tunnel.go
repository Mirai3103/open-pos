package config

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
)

const defaultTunnelGatewayPort = 8790

// TunnelConfig controls Internet access through Cloudflare Tunnel. The token is
// stored separately, encrypted.
type TunnelConfig struct {
	Enabled     bool   `json:"enabled"`
	ExposeStaff bool   `json:"expose_staff"`
	Hostname    string `json:"hostname"`
	GatewayPort int    `json:"gateway_port"`
}

func DefaultTunnel() TunnelConfig {
	return TunnelConfig{GatewayPort: defaultTunnelGatewayPort}
}

func (t TunnelConfig) validate(serverPort, postgresPort int) error {
	if t.GatewayPort < 1 || t.GatewayPort > 65535 {
		return fmt.Errorf("cổng truy cập Internet không hợp lệ: %d", t.GatewayPort)
	}
	// Only when enabled: a shop already using this port must still open.
	if t.Enabled && (t.GatewayPort == serverPort || t.GatewayPort == postgresPort) {
		return fmt.Errorf("cổng %d đang dành cho truy cập từ Internet; hãy chọn cổng khác cho dịch vụ", t.GatewayPort)
	}
	if t.Hostname != "" {
		if _, err := NormalizeHostname(t.Hostname); err != nil {
			return err
		}
	}
	return nil
}

var (
	errHostname = errors.New("tên miền không hợp lệ; hãy nhập dạng order.tenquan.vn")
	hostnameRe  = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

// NormalizeHostname accepts a bare hostname or a pasted http(s) address without a path.
func NormalizeHostname(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(raw))
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	host = strings.TrimSuffix(host, "/")
	if len(host) > 253 || !hostnameRe.MatchString(host) {
		return "", errHostname
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return "", errHostname
	}
	return host, nil
}
