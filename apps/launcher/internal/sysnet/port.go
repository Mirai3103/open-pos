package sysnet

import (
	"fmt"
	"net"
	"strconv"
)

func IsTCPPortAvailable(host string, port int) bool {
	if port < 1 || port > 65535 {
		return false
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

func FindAvailablePort(host string, preferred int) (int, error) {
	for offset := range 50 {
		candidate := preferred + offset
		if candidate > 65535 {
			break
		}
		if IsTCPPortAvailable(host, candidate) {
			return candidate, nil
		}
	}
	return 0, fmt.Errorf("no free TCP port found near %d", preferred)
}
