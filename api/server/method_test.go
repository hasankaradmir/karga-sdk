package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hasankaradmir/karga-sdk/api"
	"github.com/hasankaradmir/karga-sdk/internal/wire"
)

// A known path asked with another method gets 405 and the method to use; an unknown path keeps
// "upgrade karga-server", for a client newer than the server.
func TestWrongMethodIsNotAnOldServer(t *testing.T) {
	h := New(&execCtx{}, "dev", Options{})
	ask := func(method, path string) (*httptest.ResponseRecorder, wire.ErrorResponse) {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set(wire.Header, api.Version)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var e wire.ErrorResponse
		_ = json.NewDecoder(w.Body).Decode(&e)
		return w, e
	}
	w, e := ask(http.MethodGet, "/v1/release/list")
	if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != http.MethodPost ||
		!strings.Contains(e.Error, "use POST for /v1/release/list") || strings.Contains(e.Error, "upgrade") {
		t.Fatalf("GET /v1/list: %d %q %+v", w.Code, w.Header().Get("Allow"), e)
	}
	if _, e := ask(http.MethodPost, "/v1/no-such-thing"); !strings.Contains(e.Error, "does not know /v1/no-such-thing; upgrade karga-server") {
		t.Fatalf("unknown path: %+v", e)
	}
	// API 5 changes the gateway settings through documents only.
	for _, p := range []string{"/v1/gateway/access-log", "/v1/gateway/listen", "/v1/gateway/listeners/add", "/v1/gateway/listeners/set", "/v1/gateway/listeners/remove"} {
		if _, e := ask(http.MethodPost, p); !strings.Contains(e.Error, "does not know "+p) {
			t.Fatalf("%s: %+v", p, e)
		}
	}
}
