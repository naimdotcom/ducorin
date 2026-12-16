package network

import "net"

// Tailscale hands out addresses from the CGNAT range 100.64.0.0/10.
var tailscaleRange = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// TailscaleIPv4 returns this machine's Tailscale address, or "" when Tailscale is not connected.
func TailscaleIPv4() string {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, address := range addresses {
		ipNet, ok := address.(*net.IPNet)
		if !ok {
			continue
		}
		if ip := ipNet.IP.To4(); ip != nil && tailscaleRange.Contains(ip) {
			return ip.String()
		}
	}
	return ""
}
