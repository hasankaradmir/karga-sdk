package api

import (
	"net/http"
	"testing"
	"time"
)

// The options: the socket from the environment unless one is given, the default otherwise; the
// User-Agent; a caller's HTTP client still dials the socket.
func TestClientOptions(t *testing.T) {
	t.Setenv("KARGA_SOCKET", "/env.sock")
	for give, want := range map[string]string{"": "/env.sock", "/flag.sock": "/flag.sock"} {
		if got := NewClient(give, FromEnv()).Socket(); got != want {
			t.Errorf("NewClient(%q, FromEnv()): %s, want %s", give, got, want)
		}
	}
	if got := NewClient("").Socket(); got != DefaultSocket {
		t.Errorf("no socket, no FromEnv: %s", got)
	}
	if c := NewClient("/s", WithUserAgent("karga/1.2")); c.userAgent != "karga/1.2" || NewClient("/s").userAgent != "karga-sdk/"+Version {
		t.Errorf("user agent: %q", c.userAgent)
	}
	mine := &http.Client{Timeout: time.Minute}
	c := NewClient("/s", WithHTTPClient(mine))
	if c.hc.Timeout != time.Minute || c.hc.Transport.(*http.Transport).DialContext == nil || mine.Transport != nil {
		t.Errorf("http client: %+v (the caller's changed: %v)", c.hc, mine.Transport != nil)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}
