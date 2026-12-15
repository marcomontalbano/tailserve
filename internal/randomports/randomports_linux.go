package randomports

import (
	"os"

	"github.com/marcomontalbano/tailserve/internal/allowlist"
)

// systemRange reads the range Linux picks free ports from, usually 32768–60999.
func systemRange() (allowlist.PortRange, bool) {
	content, err := os.ReadFile("/proc/sys/net/ipv4/ip_local_port_range")
	if err != nil {
		return allowlist.PortRange{}, false
	}
	return parseRange(string(content))
}
