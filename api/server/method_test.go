package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hasankaradmir/karga-sdk/internal/wire"
)

// A known path asked with another method gets 405 and the method to use; an unknown path is an
// incompatibility: the client was built with another karga-sdk.
func TestWrongMethodIsNotAnOldServer(t *testing.T) {
	h := New(&execCtx{}, Options{})
	ask := func(method, path string) (*httptest.ResponseRecorder, wire.ErrorResponse) {
		r := httptest.NewRequest(method, path, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var e wire.ErrorResponse
		_ = json.NewDecoder(w.Body).Decode(&e)
		return w, e
	}
	w, e := ask(http.MethodGet, "/release/list")
	if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != http.MethodPost ||
		!strings.Contains(e.Error, "use POST for /release/list") || strings.Contains(e.Error, "same karga-sdk") {
		t.Fatalf("GET /release/list: %d %q %+v", w.Code, w.Header().Get("Allow"), e)
	}
	if _, e := ask(http.MethodPost, "/no-such-thing"); !strings.Contains(e.Error, "does not know /no-such-thing; build karga and karga-agent with the same karga-sdk") {
		t.Fatalf("unknown path: %+v", e)
	}
	// The gateway settings change through documents only: the old setting paths are unknown.
	for _, p := range []string{"/gateway/access-log", "/gateway/listen", "/gateway/listeners/add", "/gateway/listeners/set", "/gateway/listeners/remove"} {
		if _, e := ask(http.MethodPost, p); !strings.Contains(e.Error, "does not know "+p) {
			t.Fatalf("%s: %+v", p, e)
		}
	}
}
