package discovery

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// processArguments returns the command line of the process pid, starting with
// the program, exactly as it was started, read from /proc/<pid>/cmdline.
func processArguments(pid int) ([]string, error) {
	// The file holds the arguments, each one terminated by a NUL byte.
	content, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return nil, err
	}
	content = bytes.TrimSuffix(content, []byte{0})
	if len(content) == 0 {
		return nil, errors.New("empty command line")
	}
	return strings.Split(string(content), "\x00"), nil
}

// programName returns the name of the program file the process pid runs, such as "node".
// Linux reports a process by the name of its main thread, which programs can
// rename: Node calls it "MainThread", so lsof alone would hide that it is node.
func programName(pid int) (string, bool) {
	path, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return "", false
	}
	// A program file replaced while running, such as during an upgrade, is marked " (deleted)".
	return filepath.Base(strings.TrimSuffix(path, " (deleted)")), true
}
