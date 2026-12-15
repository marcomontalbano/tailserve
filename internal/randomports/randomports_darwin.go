package randomports

import (
	"fmt"

	"golang.org/x/sys/unix"

	"github.com/marcomontalbano/tailserve/internal/allowlist"
)

// systemRange reads the range macOS picks free ports from, 49152–65535 unless changed.
func systemRange() (allowlist.PortRange, bool) {
	first, firstErr := unix.SysctlUint32("net.inet.ip.portrange.first")
	last, lastErr := unix.SysctlUint32("net.inet.ip.portrange.last")
	if firstErr != nil || lastErr != nil {
		return allowlist.PortRange{}, false
	}
	return parseRange(fmt.Sprintf("%d %d", first, last))
}
