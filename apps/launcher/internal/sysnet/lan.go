package sysnet

import (
	"net"
	"net/netip"
	"sort"
	"strings"
)

type LANAdapter struct {
	Name      string
	IP        string
	Preferred bool
}

var virtualKeywords = []string{
	"vethernet", "hyper-v", "wsl", "docker", "vmware", "virtualbox",
	"tailscale", "zerotier", "wireguard", "loopback", "bluetooth", "hamachi",
}

func IsVirtualAdapter(name string) bool {
	lower := strings.ToLower(name)
	for _, kw := range virtualKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func DiscoverLANIPs() ([]LANAdapter, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []LANAdapter
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		virtual := IsVirtualAdapter(iface.Name)
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil {
				continue
			}
			addr, ok := netip.AddrFromSlice(v4)
			if !ok || addr.IsLoopback() || addr.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, LANAdapter{
				Name:      iface.Name,
				IP:        addr.String(),
				Preferred: !virtual && addr.IsPrivate(),
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Preferred != out[j].Preferred {
			return out[i].Preferred
		}
		return out[i].IP < out[j].IP
	})
	return out, nil
}
