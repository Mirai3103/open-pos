//go:build !windows

package sysnet

import "context"

func CheckFirewallRule(_ context.Context, _ int) (bool, error) { return false, nil }
func OpenFirewallRuleElevated(_ int) error                     { return nil }
func RemoveFirewallRuleElevated(_ int) error                   { return nil }
