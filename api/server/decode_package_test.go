package server

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A deploy request is a "request" part, then a "package" part; anything else is refused by name.
func TestDecodeWithPackage(t *testing.T) {
	s := New(&slow{}, Options{})
	body := func(parts ...string) *http.Request {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		for i := 0; i < len(parts); i += 2 {
			p, _ := mw.CreateFormField(parts[i])
			_, _ = p.Write([]byte(parts[i+1]))
		}
		_ = mw.Close()
		r := httptest.NewRequest(http.MethodPost, "/", &b)
		r.Header.Set("Content-Type", mw.FormDataContentType())
		return r
	}
	for _, c := range []struct {
		r       *http.Request
		pkg     string
		failure string
	}{
		{body("request", `{"name":"a"}`, "package", "PKG"), "PKG", ""},
		{body("other", `{}`), "", `the first part is \"other\", not request`},
		{body("request", `{"name":"a"}`, "archive", "PKG"), "", `the second part is \"archive\", not package`},
		{body("request", `{"name":"a"}`), "", "EOF"},
		{httptest.NewRequest(http.MethodPost, "/", strings.NewReader("x")), "", "request Content-Type isn't multipart/form-data"},
	} {
		w := httptest.NewRecorder()
		var req struct{ Name string }
		pkg := s.decodeWithPackage(w, c.r, &req)
		if string(pkg) != c.pkg {
			t.Errorf("package %q, want %q", pkg, c.pkg)
		}
		if c.failure == "" {
			if w.Code != http.StatusOK || req.Name != "a" {
				t.Errorf("ok: %d %+v", w.Code, req)
			}
			continue
		}
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), c.failure) {
			t.Errorf("%s: %d %s", c.failure, w.Code, w.Body.String())
		}
	}
}
