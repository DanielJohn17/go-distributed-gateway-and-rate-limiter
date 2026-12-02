package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/DanielJohn17/go-distributed-gateway-and-rate-limiter/internal/proxy"
	"github.com/DanielJohn17/go-distributed-gateway-and-rate-limiter/pkg/pool"
)

func main() {
	transport := proxy.NewPooledTransport(proxy.DefaultTransportConfig())
	forwarder := proxy.NewForwarder(transport, pool.DefaultBufferPool)

	proxyHanler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target, _ := url.Parse("http://localhost:8081")
		if err := forwarder.Forward(w, r, target); err != nil {
			fmt.Println(err)
		}
	})

	server := &http.Server{
		Addr:         ":8080",
		Handler:      proxyHanler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, context.Canceled) {
			os.Exit(1)
		}
	}()

	select {}
}
