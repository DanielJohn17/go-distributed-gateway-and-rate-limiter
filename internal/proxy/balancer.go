// Package proxy
package proxy

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DanielJohn17/go-distributed-gateway-and-rate-limiter/internal/config"
)

// ErrNoHealthyBackends is returned when no upstream backends are currently marked healthy.
var ErrNoHealthyBackends = errors.New("no healthy upstream servers available")

// UpstreamBackend represents a single upstream server instance and its live health state.
type UpstreamBackend struct {
	URL   *url.URL
	Alive atomic.Bool
}

// LoadBalancer distributes requests across healthy upstream backends using lock-free round-robin.
type LoadBalancer struct {
	name              string
	allBackends       []*UpstreamBackend
	counter           atomic.Uint64
	healthyBackends   atomic.Pointer[[]*url.URL]
	healthPath        string
	healthInterval    time.Duration
	healthCheckClient *http.Client
	stopChan          chan struct{}
	stopOnce          sync.Once
}

// NewLoadBalancer initializes a LoadBalancer for the given upstream URLs and health check settings.
func NewLoadBalancer(name string, rawURLs []string, healthPath string, healthInterval time.Duration) (*LoadBalancer, error) {
	if healthPath == "" {
		// should be changed from env
		healthPath = "/healthz"
	}
	if healthInterval <= 0 {
		healthInterval = config.HealthCheckInterval
	}

	backends := make([]*UpstreamBackend, 0, len(rawURLs))
	healthyBackends := make([]*url.URL, 0, len(rawURLs))

	for _, raw := range rawURLs {
		u, err := url.Parse(raw)
		if err != nil {
			return nil, err
		}

		backend := &UpstreamBackend{URL: u}
		// Assume upstream is alive initially
		backend.Alive.Store(true)
		backends = append(backends, backend)
		healthyBackends = append(healthyBackends, u)
	}

	lb := &LoadBalancer{
		name:           name,
		allBackends:    backends,
		healthPath:     healthPath,
		healthInterval: healthInterval,
		healthCheckClient: &http.Client{
			Timeout: config.HealthCheckClientTimeout,
		},
		stopChan: make(chan struct{}),
	}

	// Publish the initial healthy slice atomically so Next() can read without locks.
	lb.healthyBackends.Store(&healthyBackends)

	return lb, nil
}

// Next returns the next healthy upstream URL using atomic round-robin, or ErrNoHealthyBackends if none are alive.
func (lb *LoadBalancer) Next() (*url.URL, error) {
	// Load the current immutable snapshot of healthy URLs.
	ptr := lb.healthyBackends.Load()
	if ptr == nil || len(*ptr) == 0 {
		return nil, ErrNoHealthyBackends
	}

	healthy := *ptr
	n := uint64(len(*ptr))
	// Advance the counter atomically and wrap around the healthy slice length.
	idx := (lb.counter.Add(1) - 1) % n

	return healthy[idx], nil
}

// StartHealthChecker spawns a background goroutine that periodically probes all backends until ctx is canceled or Close is called.
func (lb *LoadBalancer) StartHealthChecker(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(lb.healthInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-lb.stopChan:
				return
			case <-ticker.C:
				lb.probAllbackends()
			}
		}
	}()
}

// probAllbackends probes each backend's health endpoint and atomically swaps the healthy slice if any status changed.
func (lb *LoadBalancer) probAllbackends() {
	changed := false

	for _, backend := range lb.allBackends {
		targetURL := *backend.URL
		targetURL.Path = lb.healthPath
		targetURL.RawQuery = ""

		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, targetURL.String(), nil)
		alive := false
		var probeErr error
		var statusCode int

		if err == nil {
			resp, err := lb.healthCheckClient.Do(req)
			if err == nil {
				statusCode = resp.StatusCode

				if statusCode >= 200 && statusCode < 300 {
					alive = true
				}

				_ = resp.Body.Close()
			} else {
				probeErr = err
			}
		} else {
			probeErr = err
		}

		// Atomically record state transitions so we only rebuild the healthy slice when needed.
		prev := backend.Alive.Swap(alive)
		if prev != alive {
			changed = true

			// Later add to logger
			_ = probeErr
		}
	}

	if !changed {
		return
	}

	// Build a fresh slice (copy-on-write) so concurrent Next() readers never race with updates.
	healthy := make([]*url.URL, 0, len(lb.allBackends))
	for _, backend := range lb.allBackends {
		if backend.Alive.Load() {
			healthy = append(healthy, backend.URL)
		}
	}

	lb.healthyBackends.Store(&healthy)
}

// Close stops the background health-checker goroutine idempotently.
func (lb *LoadBalancer) Close() {
	// Ensure stopChan is closed at most once to avoid panicking on repeated Close calls.
	lb.stopOnce.Do(func() {
		close(lb.stopChan)
	})
}
