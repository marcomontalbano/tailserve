package tailnet

import (
	"bytes"
	"os"
	"strings"
)

// tailscaledArguments returns the command line of the running tailscaled, and
// whether one runs. Any user can read it from /proc, even for a daemon run by root.
func tailscaledArguments() ([]string, bool) {
	processFolders, err := os.ReadDir("/proc")
	if err != nil {
		return nil, false
	}
	for _, processFolder := range processFolders {
		name, err := os.ReadFile("/proc/" + processFolder.Name() + "/comm")
		if err != nil || strings.TrimSpace(string(name)) != "tailscaled" {
			continue
		}
		commandLine, err := os.ReadFile("/proc/" + processFolder.Name() + "/cmdline")
		if err != nil {
			continue
		}
		return strings.Split(string(bytes.TrimSuffix(commandLine, []byte{0})), "\x00"), true
	}
	return nil, false
}
