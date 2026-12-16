//go:build windows

package sysnet

import (
	"context"
	"fmt"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func CheckFirewallRule(ctx context.Context, port int) (bool, error) {
	cmd := exec.CommandContext(ctx, "netsh", "advfirewall", "firewall", "show", "rule", "name="+FirewallRuleName(port))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.CombinedOutput()
	if ParseFirewallShowOutput(string(out), port) {
		return true, nil
	}
	if err != nil {
		return false, nil
	}
	return false, nil
}

// OpenFirewallRuleElevated invokes a one-shot UAC prompt to add a Private-profile TCP inbound rule.
func OpenFirewallRuleElevated(port int) error {
	args := fmt.Sprintf(
		`advfirewall firewall add rule name="%s" dir=in action=allow protocol=TCP localport=%d profile=private`,
		FirewallRuleName(port), port,
	)
	verbPtr, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	exePtr, err := windows.UTF16PtrFromString("netsh.exe")
	if err != nil {
		return err
	}
	argsPtr, err := windows.UTF16PtrFromString(args)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verbPtr, exePtr, argsPtr, nil, windows.SW_HIDE)
}

// RemoveFirewallRuleElevated invokes a one-shot UAC prompt to delete the Launcher's inbound TCP rule.
func RemoveFirewallRuleElevated(port int) error {
	args := FirewallDeleteArgs(port)
	verbPtr, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	exePtr, err := windows.UTF16PtrFromString("netsh.exe")
	if err != nil {
		return err
	}
	argsPtr, err := windows.UTF16PtrFromString(args)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verbPtr, exePtr, argsPtr, nil, windows.SW_HIDE)
}
