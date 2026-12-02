// Package proxy
package proxy

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/DanielJohn17/go-distributed-gateway-and-rate-limiter/internal/config"
	"github.com/DanielJohn17/go-distributed-gateway-and-rate-limiter/pkg/pool"
)

// Forwarder proxies incoming HTTP requests to an upstream target using a pooled transport and byte buffer pool.
type Forwarder struct {
	transport  http.RoundTripper
	bufferPool *pool.BufferPool
}

// NewForwarder creates a Forwarder with the given RoundTripper and BufferPool, falling back to package defaults if nil.
func NewForwarder(transport http.RoundTripper, bp *pool.BufferPool) *Forwarder {
	if transport == nil {
		transport = NewPooledTransport(DefaultTransportConfig())
	}
	if bp == nil {
		bp = pool.DefaultBufferPool
	}

	return &Forwarder{
		transport:  transport,
		bufferPool: bp,
	}
}

// Forward streams the incoming request to target and writes the upstream response back to w without buffering bodies in memory.
func (f *Forwarder) Forward(w http.ResponseWriter, r *http.Request, target *url.URL) error {
	ctx := r.Context()

	outURL := *target
	outURL.Path = singleJoiningSlash(target.Path, r.URL.Path)
	outURL.RawQuery = r.URL.RawQuery

	outReq, err := http.NewRequestWithContext(ctx, r.Method, outURL.String(), r.Body)
	if err != nil {
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
		return err
	}

	// Preserve known Content-Length so fixed-size uploads don't fall back to chunked encoding.
	outReq.ContentLength = r.ContentLength

	f.copyHeadersStrippingHopByHop(r.Header, outReq.Header)

	if clientIP, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		outReq.Header.Set("X-Real-IP", clientIP)
	}

	outReq.Host = target.Host

	resp, err := f.transport.RoundTrip(outReq)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			http.Error(w, "Gateway Timeout", http.StatusGatewayTimeout)
			return context.DeadlineExceeded
		}

		// Client disconnected; no response can be written.
		if errors.Is(ctx.Err(), context.Canceled) {
			return context.Canceled
		}

		http.Error(w, "Bad Gateway", http.StatusBadGateway)
		return err
	}

	// Always close the response body so the underlying TCP connection can return to the idle pool.
	defer func() { _ = resp.Body.Close() }()

	// Populate sanitized response headers before WriteHeader, as headers added afterward are ignored.
	f.copyHeadersStrippingHopByHop(resp.Header, w.Header())

	w.WriteHeader(resp.StatusCode)

	buf := f.bufferPool.Get()
	defer f.bufferPool.Put(buf)

	_, copyErr := io.CopyBuffer(w, resp.Body, *buf)

	if copyErr != nil && !errors.Is(copyErr, context.Canceled) {
		return copyErr
	}

	return nil
}

// copyHeadersStrippingHopByHop copies headers from src to dest while omitting standard and Connection-listed hop-by-hop headers.
func (f *Forwarder) copyHeadersStrippingHopByHop(src, dest http.Header) {
	var connHeaders []string
	if c := src.Get("Connection"); c != "" {
		for v := range strings.SplitSeq(c, ",") {
			connHeaders = append(connHeaders, strings.ToLower(strings.TrimSpace(v)))
		}
	}

	for k, vv := range src {
		lowerK := strings.ToLower(k)
		if config.HopByHopHeaders[lowerK] {
			continue
		}
		if slices.Contains(connHeaders, lowerK) {
			continue
		}

		for _, v := range vv {
			dest.Add(k, v)
		}
	}
}

// singleJoiningSlash joins two URL path segments with a single slash, preserving any trailing slash on b.
func singleJoiningSlash(a, b string) string {
	aSlash := strings.HasSuffix(a, "/")
	bSlash := strings.HasPrefix(b, "/")

	switch {
	case aSlash && bSlash:
		return a + b[1:]
	case !aSlash && !bSlash:
		if a == "" {
			return b
		}
		return a + "/" + b
	}

	return a + b
}
