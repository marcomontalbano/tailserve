//go:build !darwin && !linux

package discovery

import "errors"

// processArguments is only implemented on macOS and Linux; elsewhere Services have no Tool.
func processArguments(int) ([]string, error) {
	return nil, errors.New("reading process arguments is only supported on macOS and Linux")
}

// programName is only needed on Linux: elsewhere lsof already reports the program's name.
func programName(int) (string, bool) {
	return "", false
}
