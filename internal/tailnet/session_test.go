package tailnet

import (
	"errors"
	"strings"
	"testing"

	"tailscale.com/ipn"
)

func TestNotRunningReason(t *testing.T) {
	for state, want := range map[ipn.State]string{
		ipn.Stopped:          "disconnected",
		ipn.NeedsLogin:       "logged out",
		ipn.NeedsMachineAuth: "approved",
		ipn.Starting:         "connecting",
		ipn.NoState:          "not connected (nostate)",
	} {
		if got := notRunningReason(state.String()); !strings.Contains(got, want) {
			t.Errorf("notRunningReason(%s) = %q, want it to mention %q", state, got, want)
		}
	}
}

func TestNotConnectedErrorKeepsTheCauseOutOfItsMessage(t *testing.T) {
	cause := errors.New("dial unix /var/run/tailscaled.socket: connect: no such file or directory")
	err := error(&NotConnectedError{Reason: "Tailscale is not running. Open the Tailscale app, or run `tailscale up`", Cause: cause})
	if err.Error() != "Tailscale is not running. Open the Tailscale app, or run `tailscale up`" {
		t.Errorf("Error() = %q, want only the reason", err.Error())
	}
	if !errors.Is(err, cause) {
		t.Error("the cause is not reachable with errors.Is, so the log cannot show it")
	}
}
