package feedvideo

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOpaqueVideoURLPreservesRangeAndQueryWithoutExposingCDN(t *testing.T) {
	var queried string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queried = r.URL.RawQuery
		if r.Header.Get("Range") != "bytes=2-4" {
			t.Error("range lost")
		}
		w.Header().Set("Content-Range", "bytes 2-4/10")
		w.Header().Set("Content-Type", "video/mp4")
		w.WriteHeader(206)
		w.Write([]byte("abc"))
	}))
	defer srv.Close()
	transport := New(http.DefaultTransport)
	alias, e := transport.Select(srv.URL + "?token=private&rank=1")
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(alias, srv.URL) || strings.Contains(alias, "token") {
		t.Fatal("private URL leaked")
	}
	req, _ := http.NewRequest("GET", alias, nil)
	req.Header.Set("Range", "bytes=2-4")
	req.Header.Set("Authorization", "must-not-forward")
	resp, e := transport.RoundTrip(req)
	if e != nil {
		t.Fatal(e)
	}
	body, e := io.ReadAll(resp.Body)
	resp.Body.Close()
	if e != nil || string(body) != "abc" || queried != "token=private&rank=1" ||
		resp.StatusCode != 206 ||
		resp.Request.URL.String() != alias {
		t.Fatal("source or response changed")
	}
	transport.Select(srv.URL + "?new=1")
	if _, e = transport.RoundTrip(req); e == nil || strings.Contains(e.Error(), "private") {
		t.Fatal("stale URL not revoked or leaked")
	}
}
func TestFeedVideoRejectsUnsafeSourcesAndSanitizesErrors(t *testing.T) {
	transport := New(http.DefaultTransport)
	for _, raw := range []string{"file:///private", "http://u:p@example.com/video", "https://json-feed.invalid/1", "https://example.com/a#fragment"} {
		if _, e := transport.Select(raw); e == nil {
			t.Fatal("unsafe source accepted")
		}
	}
	srv := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "file:///private?token=secret", 302) },
		),
	)
	defer srv.Close()
	alias, e := transport.Select(srv.URL + "?token=secret")
	if e != nil {
		t.Fatal(e)
	}
	req, _ := http.NewRequest("GET", alias, nil)
	_, e = transport.RoundTrip(req)
	if e == nil || strings.Contains(e.Error(), "secret") || strings.Contains(e.Error(), srv.URL) {
		t.Fatalf("private transport error %v", e)
	}
}

// A single budget is shared by all range responses for an opened feed video.
func TestTransferBudgetIsSharedAndCannotOvershoot(t *testing.T) {
	budget := &atomic.Int64{}
	budget.Store((512 << 20) - 3)
	cancel := func() {}
	a := &boundedBody{
		ReadCloser: io.NopCloser(strings.NewReader("abcdefgh")),
		read:       budget,
		cancel:     cancel,
	}
	b := &boundedBody{
		ReadCloser: io.NopCloser(strings.NewReader("abcdefgh")),
		read:       budget,
		cancel:     cancel,
	}
	got := make([]byte, 10)
	n, e := a.Read(got)
	if e != nil || n != 3 || budget.Load() != 512<<20 {
		t.Fatal("transfer cap overshot", n, e)
	}
	if n, e = b.Read(got); n != 0 || e == nil {
		t.Fatal("second range bypassed the shared budget")
	}
}

// Compatibility headers belong only to opaque feed video requests.
func TestFeedVideoCompatibilityHeadersStayScoped(t *testing.T) {
	var baseCalls int
	transport := New(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		baseCalls++
		if r.Header.Get("Referer") != "" || r.Header.Get("User-Agent") != "" ||
			r.Header.Get("Priority") != "" {
			t.Error("non-feed request headers changed")
		}
		return videoResponse(r, 200), nil
	}))
	transport.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Priority") != "i" {
			t.Error("incremental media priority missing")
		}
		if !strings.Contains(r.UserAgent(), "Chrome/") {
			t.Error("browser-compatible user agent missing")
		}
		if r.Referer() != "https://media.example/video.mp4" {
			t.Error("missing or private referrer")
		}
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("credentials forwarded")
		}
		if r.Header.Get("Range") != "bytes=0-4095" {
			t.Error("range lost")
		}
		return videoResponse(r, 206), nil
	})
	alias, _ := transport.Select("https://media.example/video.mp4?token=private")
	req, _ := http.NewRequest("GET", alias, nil)
	req.Header.Set("Cookie", "private-cookie")
	req.Header.Set("Authorization", "private-authorization")
	req.Header.Set("Referer", "https://private.example/")
	req.Header.Set("Range", "bytes=0-4095")
	resp, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	ordinary, _ := http.NewRequest("GET", "https://ordinary.example/video", nil)
	resp, err = transport.RoundTrip(ordinary)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if baseCalls != 1 {
		t.Fatal("ordinary request did not use base transport")
	}
}

func TestFeedVideoRedirectReferrerPolicy(t *testing.T) {
	for _, tc := range []struct{ name, target, referer string }{
		{"same-origin", "https://media.example/next.mp4?token=new", "https://media.example/next.mp4"},
		{"cross-host", "https://other.example/next.mp4", ""},
		{"cross-port", "https://media.example:8443/next.mp4", ""},
		{"downgrade", "http://media.example/next.mp4", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := New(http.DefaultTransport)
			calls := 0
			transport.client.Transport = roundTripFunc(
				func(r *http.Request) (*http.Response, error) {
					calls++
					resp := videoResponse(r, 200)
					if calls == 1 {
						resp.StatusCode = 302
						resp.Header.Set("Location", tc.target)
					} else {
						if r.Referer() != tc.referer {
							t.Error("redirect referrer missing or leaked")
						}
						if r.Header.Get("Priority") != "i" {
							t.Error("incremental media priority missing")
						}
						if !strings.Contains(r.UserAgent(), "Chrome/") {
							t.Error("redirect user agent lost")
						}
						if r.Header.Get("Cookie") != "" {
							t.Error("cookie forwarded")
						}
					}
					return resp, nil
				},
			)
			alias, _ := transport.Select("https://media.example/start.mp4?token=private")
			req, _ := http.NewRequest("GET", alias, nil)
			resp, err := transport.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if calls != 2 {
				t.Fatal("redirect not followed")
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func videoResponse(r *http.Request, status int) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("video")),
		Request:    r,
	}
}
