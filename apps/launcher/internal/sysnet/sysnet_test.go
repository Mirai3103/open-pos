package sysnet

import (
	"bytes"
	"fmt"
	"image/png"
	"net"
	"testing"
)

func TestIsVirtualAdapter(t *testing.T) {
	if !IsVirtualAdapter("vEthernet (WSL)") || !IsVirtualAdapter("DockerNAT") || !IsVirtualAdapter("Tailscale") {
		t.Errorf("expected virtual adapters to be detected")
	}
	if IsVirtualAdapter("Wi-Fi") || IsVirtualAdapter("Ethernet") {
		t.Errorf("physical adapters must not be flagged virtual")
	}
}

func TestIsTCPPortAvailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	busyPort := ln.Addr().(*net.TCPAddr).Port
	if IsTCPPortAvailable("127.0.0.1", busyPort) {
		t.Errorf("expected busy port %d to be unavailable", busyPort)
	}
	freePort, err := FindAvailablePort("127.0.0.1", busyPort)
	if err != nil || freePort == busyPort {
		t.Fatalf("FindAvailablePort(%d) = (%d, %v)", busyPort, freePort, err)
	}
}

func TestGenerateLocalAccessQR_ValidatesURLAndProducesPNG(t *testing.T) {
	// Rejects URL with credentials or query string per CONTEXT.md Local Access QR rule.
	if _, err := GenerateLocalAccessQR("http://user:pass@192.168.1.50:8080", 256); err == nil {
		t.Errorf("expected error for URL with userinfo")
	}
	if _, err := GenerateLocalAccessQR("http://192.168.1.50:8080?token=abc", 256); err == nil {
		t.Errorf("expected error for URL with query string")
	}

	pngBytes, err := GenerateLocalAccessQR("http://192.168.1.50:8080", 256)
	if err != nil {
		t.Fatalf("GenerateLocalAccessQR error = %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("invalid PNG output: %v", err)
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Errorf("unexpected QR dimensions: %v", img.Bounds())
	}
}

func TestParseFirewallShowOutput(t *testing.T) {
	if !ParseFirewallShowOutput(fmt.Sprintf("Rule Name: %s\nEnabled: Yes\n", FirewallRuleName(8080)), 8080) {
		t.Errorf("expected matching rule to parse true")
	}
	if ParseFirewallShowOutput("No rules match the specified criteria.", 8080) {
		t.Errorf("expected missing rule to parse false")
	}
}

func TestFirewallDeleteArgs(t *testing.T) {
	got := FirewallDeleteArgs(18080)
	want := fmt.Sprintf(`advfirewall firewall delete rule name="%s"`, FirewallRuleName(18080))
	if got != want {
		t.Fatalf("FirewallDeleteArgs(18080) = %q, want %q", got, want)
	}
}
