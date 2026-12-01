package packages

import (
	"slices"
	"testing"

	"github.com/hasankaradmir/karga-sdk/resource"
)

// Secrets lists writeOnly values and Secret values, with the forms a template may give them,
// longest first.
func TestManifestSecrets(t *testing.T) {
	m := &Manifest{
		Values:      map[string]any{"db": map[string]any{"password": "hunter2-long", "user": "app"}, "keys": []any{"k1", map[string]any{"x": "deep"}, ""}},
		SecretPaths: [][]string{{"db", "password"}, {"keys"}},
		Documents: []Document{{Resource: resource.Resource{Kind: resource.KindSecret, Spec: &resource.SecretSpec{Values: map[string]string{"a": "short", "b": "hunter2-long"}}}},
			{Resource: resource.Resource{Kind: resource.KindConfig, Spec: &resource.ConfigSpec{Files: map[string]string{"c": "not-secret"}}}}},
	}
	want := []string{"aHVudGVyMi1sb25n", "hunter2-long", "ZGVlcA==", "c2hvcnQ=", "c2hvcnQ", "ZGVlcA", "short", "deep", "k1"}
	if got := m.Secrets(); !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
