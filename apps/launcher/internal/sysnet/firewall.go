package sysnet

import (
	"fmt"
	"strings"
)

func FirewallRuleName(port int) string {
	return fmt.Sprintf("Open POS Server (TCP %d)", port)
}

func ParseFirewallShowOutput(out string, port int) bool {
	return strings.Contains(out, FirewallRuleName(port))
}
