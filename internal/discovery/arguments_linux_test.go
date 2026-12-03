package discovery

import (
	"os"
	"path/filepath"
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

func TestProgramNameOfThisProcess(t *testing.T) {
	name, found := programName(os.Getpid())
	if want := filepath.Base(os.Args[0]); !found || name != want {
		t.Errorf("programName() = %q, %v; want %q", name, found, want)
	}
}
