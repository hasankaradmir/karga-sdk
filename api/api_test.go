package api

import (
	"fmt"
	"testing"
)

// Version is Major.Minor: the constants cannot drift apart.
func TestVersionIsMajorMinor(t *testing.T) {
	if want := fmt.Sprintf("%d.%d", Major, Minor); Version != want {
		t.Fatalf("Version %q, Major.Minor %q", Version, want)
	}
}
