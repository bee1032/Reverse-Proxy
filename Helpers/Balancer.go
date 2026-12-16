package Helpers

import (
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

var (
	backends         []*Backend
	weightedBackends []*Backend
	current          atomic.Uint64

	errOriginDown = errors.New("origin server is down")
)

func BuildBackends(servers string, transport *http.Transport) (int, error) {
	for _, raw := range strings.Split(servers, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}

		target, err := url.Parse(raw)
		if err != nil {
			return 0, err
		}

		b := &Backend{
			URL:    target,
			Weight: len(backends) + 1,
		}
		b.Proxy = httputil.NewSingleHostReverseProxy(target)
		b.Proxy.Transport = transport
		b.Proxy.ModifyResponse = func(resp *http.Response) error {
			switch resp.StatusCode {
			case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
				return errOriginDown
			}
			return nil
		}
		b.Proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			b.Online.Store(false)
			WriteUnavailable(w, r)
		}

		backends = append(backends, b)
		go startHealth(b, 5*time.Second)
	}

	if len(backends) == 0 {
		return 0, errors.New("No backend servers configured")
	}

	buildWeightedBackends()

	return len(backends), nil
}

func nextBackend() *Backend {
	n := uint64(len(weightedBackends))

	if n == 0 {
		return nil
	}

	index := current.Add(1) - 1

	for i := uint64(0); i < n; i++ {
		b := weightedBackends[(index+i)%n]

		if b.Online.Load() {
			return b
		}
	}

	return nil
}

func anyOnline() bool {
	for _, b := range backends {
		if b.Online.Load() {
			return true
		}
	}
	return false
}

func buildWeightedBackends() {
	weightedBackends = nil

	for _, b := range backends {
		if b.Weight <= 0 {
			continue
		}

		for i := 0; i < b.Weight; i++ {
			weightedBackends = append(weightedBackends, b)
		}
	}
}

func ProxyRequest(w http.ResponseWriter, r *http.Request) {
	b := nextBackend()

	if b == nil {
		WriteUnavailable(w, r)
		return
	}

	b.Connections.Add(1)
	defer b.Connections.Add(-1)

	b.Proxy.ServeHTTP(w, r)
}
