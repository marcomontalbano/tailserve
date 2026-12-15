package randomports

import (
	"testing"

	"github.com/marcomontalbano/tailserve/internal/allowlist"
)

func TestParseRange(t *testing.T) {
	for text, want := range map[string]*allowlist.PortRange{
		"32768\t60999\n": {First: 32768, Last: 60999},
		"49152 65535":    {First: 49152, Last: 65535},
		"60999 32768":    nil,
		"0 100":          nil,
		"70000 80000":    nil,
		"32768":          nil,
		"":               nil,
	} {
		got, found := parseRange(text)
		if want == nil {
			if found {
				t.Errorf("parseRange(%q) = %v, want no range", text, got)
			}
			continue
		}
		if !found || got != *want {
			t.Errorf("parseRange(%q) = %v, %v; want %v", text, got, found, *want)
		}
	}
}

func TestRangeOfThisSystem(t *testing.T) {
	portRange := Range()
	if portRange.First == 0 || portRange.First > portRange.Last {
		t.Errorf("Range() = %v, want a valid range", portRange)
	}
	t.Logf("random ports on this system: %v", portRange)
}
