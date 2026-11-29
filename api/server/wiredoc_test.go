package server

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

// docs/wire.md lists every endpoint the server serves, and no other.
func TestWireDocListsTheEndpoints(t *testing.T) {
	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile("../../docs/wire.md")
	if err != nil {
		t.Fatal(err)
	}
	served := paths(regexp.MustCompile(`HandleFunc\("POST (/v1/[a-z/-]+)"`), src)
	listed := paths(regexp.MustCompile("(?m)^\\| `(/v1/[a-z/-]+)`"), doc)
	if !slices.Equal(served, listed) {
		t.Fatalf("served %v\nlisted in docs/wire.md %v", served, listed)
	}
}

func paths(re *regexp.Regexp, b []byte) []string {
	var out []string
	for _, m := range re.FindAllSubmatch(b, -1) {
		out = append(out, string(m[1]))
	}
	slices.Sort(out)
	return out
}
