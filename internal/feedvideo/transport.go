// Package feedvideo keeps feed/CDN credentials out of the player's public URL,
// errors, diagnostics and metadata while retaining its normal ranged playback.
package feedvideo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ygelfand/libcountertop/pkg/fetch"
)

const host = "json-feed.invalid"

// Some video CDNs require both a browser-compatible User-Agent and a referrer.
// Keep this compatibility policy confined to feed video requests, without cookies.
const videoUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36"

func videoHeaders(r *http.Request, referrer bool) {
	r.Header.Set("User-Agent", videoUserAgent)
	// Video ranges are consumed incrementally. Some CDNs also expect this
	// browser-compatible HTTP priority signal alongside User-Agent and Referer.
	r.Header.Set("Priority", "i")
	r.Header.Del("Referer")
	if referrer {
		// Never copy feed credentials or signed query parameters into a header.
		u := *r.URL
		u.User = nil
		u.RawQuery = ""
		u.ForceQuery = false
		u.Fragment = ""
		u.RawFragment = ""
		r.Header.Set("Referer", u.String())
	}
}

func sameOrigin(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && a.Host == b.Host
}

var errUnavailable = errors.New("feed video unavailable; refresh expired links or check the codec")

type Transport struct {
	Base    http.RoundTripper
	mu      sync.Mutex
	current string
	id      uint64
	budget  *atomic.Int64
	client  *http.Client
}

func New(base http.RoundTripper) *Transport {
	c := fetch.Client(0)
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !valid(r.URL.String()) {
			return errUnavailable
		}
		// net/http otherwise derives Referer from the previous URL, which can
		// expose signed query parameters even on a cross-origin redirect.
		videoHeaders(r, len(via) > 0 && sameOrigin(r.URL, via[0].URL))
		return nil
	}
	return &Transport{Base: base, client: c}
}
func valid(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && len(raw) <= 4096 && (u.Scheme == "https" || u.Scheme == "http") &&
		u.Hostname() != "" &&
		u.Hostname() != host &&
		u.User == nil &&
		u.Fragment == ""
}
func (t *Transport) Select(raw string) (string, error) {
	if !valid(raw) {
		return "", errUnavailable
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.budget = &atomic.Int64{}
	t.id++
	t.current = raw
	return fmt.Sprintf("https://%s/%d", host, t.id), nil
}
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Hostname() != host {
		return t.Base.RoundTrip(req)
	}
	t.mu.Lock()
	raw, id, budget := t.current, t.id, t.budget
	t.mu.Unlock()
	if req.URL.Path != fmt.Sprintf("/%d", id) || raw == "" {
		return nil, errUnavailable
	}
	target, _ := url.Parse(raw)
	clone := req.Clone(req.Context())
	clone.URL = target
	clone.Host = ""
	clone.Header = make(http.Header)
	for _, key := range []string{"Range", "Accept"} {
		if v := req.Header.Get(key); v != "" {
			clone.Header.Set(key, v)
		}
	}
	videoHeaders(clone, true)
	// A header deadline plus a no-progress body deadline bounds broken sources
	// without imposing a total duration on normal streamed video.
	ctx, cancel := context.WithCancel(clone.Context())
	timer := time.AfterFunc(15*time.Second, cancel)
	resp, e := t.client.Do(clone.Clone(ctx))
	timer.Stop()
	if e != nil {
		cancel()
		return nil, errUnavailable
	}
	if (resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent) ||
		resp.ContentLength > 512<<20 {
		resp.Body.Close()
		cancel()
		return nil, errUnavailable
	}
	resp.Request = req
	resp.Header.Del("Location")
	resp.Body = &boundedBody{ReadCloser: resp.Body, cancel: cancel, read: budget}
	return resp, nil
}

type boundedBody struct {
	io.ReadCloser
	read   *atomic.Int64
	cancel context.CancelFunc
}

func (b *boundedBody) Close() error { b.cancel(); return b.ReadCloser.Close() }
func (b *boundedBody) Read(p []byte) (int, error) {
	// Existing player range chunks stay bounded; non-ranged streams get a finite cap.
	if len(p) == 0 {
		return 0, nil
	}
	take := 0
	for {
		used := b.read.Load()
		if used >= 512<<20 {
			b.cancel()
			return 0, errUnavailable
		}
		take = int(min(int64(len(p)), 512<<20-used))
		if b.read.CompareAndSwap(used, used+int64(take)) {
			break
		}
	}
	timer := time.AfterFunc(20*time.Second, func() { _ = b.ReadCloser.Close() })
	n, e := b.ReadCloser.Read(p[:take])
	timer.Stop()
	b.read.Add(int64(n - take))
	if e != nil && e != io.EOF {
		return n, errUnavailable
	}
	return n, e
}
