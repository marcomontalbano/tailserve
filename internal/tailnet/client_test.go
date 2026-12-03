package tailnet

import "testing"

func TestSocketPath(t *testing.T) {
	snapDaemon := []string{"/snap/tailscale/168/bin/tailscaled", "--socket", "/var/snap/tailscale/common/socket/tailscaled.sock", "--statedir", "/var/snap/tailscale/common"}

	for _, test := range []struct {
		name            string
		override        string
		daemonArguments []string
		want            string
	}{
		{"override wins", "/custom/tailscaled.sock", snapDaemon, "/custom/tailscaled.sock"},
		{"the snap's --socket", "", snapDaemon, "/var/snap/tailscale/common/socket/tailscaled.sock"},
		{"--socket=path", "", []string{"tailscaled", "--socket=/run/ts.sock"}, "/run/ts.sock"},
		{"-socket path", "", []string{"tailscaled", "-socket", "/run/ts.sock"}, "/run/ts.sock"},
		{"no --socket keeps the default", "", []string{"tailscaled", "--state=/var/lib/tailscale/tailscaled.state"}, ""},
		{"a value named socket is not the flag", "", []string{"tailscaled", "--statedir", "socket"}, ""},
		{"no daemon keeps the default", "", nil, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := socketPath(test.override, test.daemonArguments); got != test.want {
				t.Errorf("socketPath() = %q, want %q", got, test.want)
			}
		})
	}
}
