package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/joho/godotenv"
)

var unavailableBody []byte
var totalRequests atomic.Int64
var balancers []*Balancer

type ErrorFormat struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  bool   `json:"status"`
}

type HealthBody struct {
	Status bool `json:"status"`
}

type ConnectionsResponse struct {
	Requests int64           `json:"requests"`
	Backends []BackendStatus `json:"backends"`
}

type BackendStatus struct {
	URL    string `json:"url"`
	Online bool   `json:"online"`
}

type Backend struct {
	URL         *url.URL
	Proxy       *httputil.ReverseProxy
	Online      atomic.Bool
	Connections atomic.Int64
	Weight      int
}

type Balancer struct {
	URL    *url.URL
	Online atomic.Bool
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

	for _, raw := range strings.Split(BACKEND_SERVERS, ",") {
		raw = strings.TrimSpace(raw)

		if raw == "" {
			continue
		}

		target, err := url.Parse(raw)
		if err != nil {
			log.Fatal(err)
		}

		b := &Balancer{
			URL: target,
		}

		go startBalancerHealth(b, 5*time.Second)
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

	mux.HandleFunc("GET /v1/info", connectionsHandler)
	mux.HandleFunc("GET /v1/health/", healthcheck)

	mux.Handle("/", trackConnections(http.HandlerFunc(proxyRequest)))

	log.Printf("Proxy listening on %s with %d backends", PROXYPORT, len(backends))

	server := &http.Server{
		Addr:              ":" + PROXYPORT,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	log.Println("Shutting down...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Println("Forced shutdown:", err)
	}

	log.Println("Stopped")
}

func trackConnections(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		totalRequests.Add(1)

		next.ServeHTTP(w, r)
	})
}

func connectionsHandler(w http.ResponseWriter, r *http.Request) {
	response := ConnectionsResponse{
		Requests: totalRequests.Load(),
	}

	for _, b := range backends {
		response.Backends = append(response.Backends, BackendStatus{
			URL:    b.URL.String(),
			Online: b.Online.Load(),
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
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
