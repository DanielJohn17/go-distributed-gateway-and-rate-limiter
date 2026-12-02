// Package config
package config

import "time"

// Constants

const (
	// DefaultBufferSize is standard 32KB buffer for io.CopyBuffer
	DefaultBufferSize = 32 * 1024

	// MaxIdleConns limits the total number of idle keep-alive connections across all hosts.
	MaxIdleConns = 2000
	// MaxIdleConnsPerHost limits the number of idle keep-alive connections per upstream host.
	MaxIdleConnsPerHost = 500
	// IdleConnTimeOut is the maximum time an idle connection remains in the pool before closing.
	IdleConnTimeOut = 90 * time.Second
	// DialTimeOut is the maximum time to wait for a TCP connection to an upstream host.
	DialTimeOut = 5 * time.Second
	// KeepAlive is the interval between TCP keep-alive probes on active connections.
	KeepAlive = 30 * time.Second
	// ResponseHeaderTimeout is the maximum time to wait for an upstream response's headers.
	ResponseHeaderTimeout = 10 * time.Second
	// TLSHandshakeTimeout is the maximum time to wait for a TLS handshake with an upstream host.
	TLSHandshakeTimeout = 5 * time.Second
	// ExpectContinueTimeout is the maximum time to wait for a server's first response headers after sending Expect: 100-continue.
	ExpectContinueTimeout = 1 * time.Second
)

var HopByHopHeaders = map[string]bool{
	"connection":          true,
	"keep-alive":          true,
	"proxy-authenticate":  true,
	"proxy-authorization": true,
	"te":                  true,
	"trailers":            true,
	"transfer-encoding":   true,
	"upgreade":            true,
}
