package tailnet

import (
	"os"
	"strings"

	"tailscale.com/client/local"
)

// SocketVariable names the environment variable that points tailserve at the
// Tailscale socket, for an install where tailserve cannot find it by itself.
const SocketVariable = "TAILSERVE_TAILSCALE_SOCKET"

// NewClient returns a client for the Tailscale daemon of this machine, at the socket socketPath picks.
func NewClient() *local.Client {
	daemonArguments, _ := tailscaledArguments()
	return &local.Client{Socket: socketPath(os.Getenv(SocketVariable), daemonArguments)}
}

// socketPath returns the Tailscale socket to use: override when set, else the
// one the running tailscaled was started with, else "" for Tailscale's default.
// Installs like the Tailscale snap put the socket elsewhere and say so with --socket.
func socketPath(override string, daemonArguments []string) string {
	if override != "" {
		return override
	}
	return socketArgument(daemonArguments)
}

// socketArgument returns the value of --socket in arguments, written as
// "--socket path" or "--socket=path" with one or two dashes; "" when absent.
func socketArgument(arguments []string) string {
	for index, argument := range arguments {
		name, value, hasValue := strings.Cut(strings.TrimLeft(argument, "-"), "=")
		if !strings.HasPrefix(argument, "-") || name != "socket" {
			continue
		}
		if hasValue {
			return value
		}
		if index+1 < len(arguments) {
			return arguments[index+1]
		}
	}
	return ""
}
