package Helpers

import (
	"net/http"
	"net/url"
	"strings"
	"time"
)

var balancers []*Balancer

func StartBalancers(servers string) error {
	for _, raw := range strings.Split(servers, ",") {
		raw = strings.TrimSpace(raw)

		if raw == "" {
			continue
		}

		target, err := url.Parse(raw)
		if err != nil {
			return err
		}

		b := &Balancer{
			URL: target,
		}

		balancers = append(balancers, b)
		go startBalancerHealth(b, 5*time.Second)
	}

	return nil
}

func startHealth(b *Backend, interval time.Duration) {
	client := &http.Client{
		Timeout: 2 * time.Second,
	}

	check := func() {
		resp, err := client.Get(b.URL.String() + "/")
		if err != nil {
			b.Online.Store(false)
			return
		}

		resp.Body.Close()

		b.Online.Store(resp.StatusCode == http.StatusOK)
	}

	check()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		check()
	}
}

func startBalancerHealth(b *Balancer, interval time.Duration) {
	client := &http.Client{
		Timeout: 2 * time.Second,
	}

	check := func() {
		resp, err := client.Get(b.URL.String() + "/v1/health/")

		if err != nil {
			b.Online.Store(false)
			return
		}

		resp.Body.Close()

		b.Online.Store(resp.StatusCode == http.StatusAccepted)
	}

	check()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		check()
	}
}
