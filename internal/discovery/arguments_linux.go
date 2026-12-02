package discovery

import (
	"bytes"
	"errors"
	"fmt"
	"os"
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
