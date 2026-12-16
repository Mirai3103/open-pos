package sysnet

import (
	"fmt"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
)

func FirewallRuleName(port int) string {
	appName := strings.TrimSpace(strings.ReplaceAll(brand.Current().AppName, `"`, ""))
	if appName == "" {
		appName = "Open POS"
	}
	return fmt.Sprintf("%s Server (TCP %d)", appName, port)
}

func ParseFirewallShowOutput(out string, port int) bool {
	return strings.Contains(out, FirewallRuleName(port))
}

func FirewallDeleteArgs(port int) string {
	return fmt.Sprintf(`advfirewall firewall delete rule name="%s"`, FirewallRuleName(port))
}
