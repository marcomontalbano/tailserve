package discovery

import (
	"os"
	"slices"
	"testing"
)

func TestProcessArgumentsOfThisProcess(t *testing.T) {
	arguments, err := processArguments(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(arguments, os.Args) {
		t.Errorf("processArguments() = %q, want %q", arguments, os.Args)
	}
}
