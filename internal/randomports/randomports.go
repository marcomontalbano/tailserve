// Package randomports finds the range of ports the system picks from when a
// program asks for any free port, as programs do for their internal servers.
package randomports

import (
	"strconv"
	"strings"

	"github.com/marcomontalbano/tailserve/internal/allowlist"
)

// fallback is the range IANA reserves for such ports, used when the system's own cannot be read.
var fallback = allowlist.PortRange{First: 49152, Last: 65535}

// Range returns the system's range of randomly picked ports, or fallback when it cannot be read.
func Range() allowlist.PortRange {
	if portRange, found := systemRange(); found {
		return portRange
	}
	return fallback
}

// parseRange reads two port numbers separated by spaces or tabs, as Linux writes them: "32768\t60999".
func parseRange(text string) (allowlist.PortRange, bool) {
	fields := strings.Fields(text)
	if len(fields) != 2 {
		return allowlist.PortRange{}, false
	}
	first, firstErr := strconv.ParseUint(fields[0], 10, 16)
	last, lastErr := strconv.ParseUint(fields[1], 10, 16)
	if firstErr != nil || lastErr != nil || first == 0 || first > last {
		return allowlist.PortRange{}, false
	}
	return allowlist.PortRange{First: uint16(first), Last: uint16(last)}, true
}
