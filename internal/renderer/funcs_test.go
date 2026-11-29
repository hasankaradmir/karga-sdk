package renderer

import (
	"flag"
	"os"
	"slices"
	"strings"
	"testing"
	"text/template"
)

var updateFuncs = flag.Bool("update-funcs", false, "rewrite testdata/funcs.txt")

// The template functions are a snapshot: a sprig upgrade that adds one (it could read the host or
// be non-deterministic) fails here until it is allowed or denied on purpose.
func TestFuncSet(t *testing.T) {
	fm := funcMap(template.New("t"), &budget{})
	var names []string
	for n := range fm {
		if _, d := denied[n]; !d {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	got := strings.Join(names, "\n") + "\n"
	if *updateFuncs {
		if err := os.WriteFile("testdata/funcs.txt", []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile("testdata/funcs.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("the template functions changed (allow or deny each new one, then -update-funcs):\n%s", diffNames(string(want), got))
	}
}

func diffNames(want, got string) string {
	w, g := strings.Fields(want), strings.Fields(got)
	var b strings.Builder
	for _, n := range g {
		if !slices.Contains(w, n) {
			b.WriteString("+ " + n + "\n")
		}
	}
	for _, n := range w {
		if !slices.Contains(g, n) {
			b.WriteString("- " + n + "\n")
		}
	}
	return b.String()
}
