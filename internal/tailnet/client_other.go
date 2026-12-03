//go:build !linux

package tailnet

// tailscaledArguments is only needed on Linux: elsewhere Tailscale's client finds the daemon by itself.
func tailscaledArguments() ([]string, bool) {
	return nil, false
}
