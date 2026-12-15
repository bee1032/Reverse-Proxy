package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/joho/godotenv"
)

var unavailableBody []byte

type ErrorFormat struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  bool   `json:"status"`
}

type HealthBody struct {
	Status bool `json:"status"`
}

type Backend struct {
	URL         *url.URL
	Proxy       *httputil.ReverseProxy
	Online      atomic.Bool
	Connections atomic.Int64
	Weight      int
}

var (
	backends []*Backend
	current  atomic.Uint64

	TARGETPORT      string
	PROXYPORT       string
	SECRETKEY       string
	LOADKEY         string
	BACKEND_SERVERS string
)

var weightedBackends []*Backend

func main() {
	mux := http.NewServeMux()
	var err3 error
	unavailableBody, err3 = json.Marshal(ErrorFormat{
		Code:    http.StatusBadGateway,
		Message: "Backend server is unavailable",
		Status:  false,
	})

	if err3 != nil {
		log.Fatal(err3)
	}

	err2 := godotenv.Load()
	if err2 != nil {
		log.Fatal("Error loading .env file")
	}

	TARGETPORT = os.Getenv("TARGETPORT")
	PROXYPORT = os.Getenv("PROXYPORT")
	SECRETKEY = os.Getenv("SECRETKEY")
	LOADKEY = os.Getenv("LOADKEY")
	BACKEND_SERVERS = os.Getenv("BACKEND_SERVERS")

	if BACKEND_SERVERS == "" {
		BACKEND_SERVERS = fmt.Sprintf("http://localhost:%s", TARGETPORT)
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,

		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,

		MaxIdleConns:          200,
		MaxIdleConnsPerHost:   100,
		MaxConnsPerHost:       200,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,

		ForceAttemptHTTP2: true,
	}

	for _, raw := range strings.Split(BACKEND_SERVERS, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}

		target, err := url.Parse(raw)
		if err != nil {
			log.Fatal(err)
		}

		b := &Backend{
			URL:    target,
			Weight: len(backends) + 1,
		}
		b.Proxy = httputil.NewSingleHostReverseProxy(target)
		b.Proxy.Transport = transport
		b.Proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			b.Online.Store(false)
			writeUnavailable(w)
		}

		backends = append(backends, b)
		go startHealth(b, 5*time.Second)
	}

	if len(backends) == 0 {
		log.Fatal("No backend servers configured")
	}

	buildWeightedBackends()

	mux.HandleFunc("GET /v1/health/", healthcheck)

	mux.HandleFunc("/", proxyRequest)

	log.Printf("Proxy listening on %s with %d backends", PROXYPORT, len(backends))

	server := &http.Server{
		Addr:              ":" + PROXYPORT,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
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

func proxyRequest(w http.ResponseWriter, r *http.Request) {
	b := nextBackend()

	if b == nil {
		writeUnavailable(w)
		return
	}

	b.Connections.Add(1)
	defer b.Connections.Add(-1)

	b.Proxy.ServeHTTP(w, r)
}

func writeUnavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	w.Write(unavailableBody)
}

func Response(w http.ResponseWriter, Code int, Message string, Status bool) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(Code)

	json.NewEncoder(w).Encode(ErrorFormat{
		Code:    Code,
		Message: Message,
		Status:  Status,
	})
}

func healthcheck(w http.ResponseWriter, r *http.Request) {
	if anyOnline() {
		Response(w, http.StatusAccepted, "Online", true)
	} else {
		Response(w, http.StatusServiceUnavailable, "Offline", false)
	}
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
