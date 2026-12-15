//go:build !darwin && !linux

package randomports

import "github.com/marcomontalbano/tailserve/internal/allowlist"

// systemRange is not read on other systems, which use fallback.
func systemRange() (allowlist.PortRange, bool) {
	return allowlist.PortRange{}, false
}
