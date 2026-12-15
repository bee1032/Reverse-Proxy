package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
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

var (
	IsOnline     atomic.Bool
	IsLoadOnline atomic.Bool

	TARGETPORT string
	PROXYPORT  string
	SECRETKEY  string
	LOADKEY    string
)

func main() {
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

	target, err := url.Parse(fmt.Sprintf("http://localhost:%s", TARGETPORT))
	if err != nil {
		log.Fatal(err)
	}

	proxy := httputil.NewSingleHostReverseProxy(target)

	proxy.Transport = &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns:        200,
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     90 * time.Second,
		ForceAttemptHTTP2:   true,
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		IsOnline.Store(true)
		writeUnavailable(w)
	}

	http.HandleFunc("POST /v1/health/", healthcheck)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if IsOnline.Load() {
			proxy.ServeHTTP(w, r)
		} else {
			IsOnline.Store(false)
			writeUnavailable(w)
		}
	})

	go startHealth(target.String(), 5*time.Second)

	log.Printf("Proxy listening on %s", PROXYPORT)

	if err := http.ListenAndServe(":"+PROXYPORT, nil); err != nil {
		log.Fatal(err)
	}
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
	TestKey := r.Header.Get("Key")
	Load := r.Header.Get("Load")
	LoadKey := r.Header.Get("LoadKey")

	var body HealthBody

	if Load == "true" {
		if LoadKey == LOADKEY {
			IsLoadOnline.Store(true)
			w.Header().Set("Content-Type", "application/json")
			Response(w, http.StatusAccepted, "Load online", true)
			return
		}
	}

	if TestKey == "" {
		w.Header().Set("Content-Type", "application/json")
		Response(w, http.StatusBadRequest, "No Key", false)
		return
	}

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			Response(w, http.StatusRequestEntityTooLarge, "Body too large", false)
			return
		}
		writeUnavailable(w)
		return
	}

	if TestKey != SECRETKEY {
		w.Header().Set("Content-Type", "application/json")
		Response(w, http.StatusUnauthorized, "Wrong Key", false)
		return
	}

	if body.Status == true {
		w.Header().Set("Content-Type", "application/json")
		Response(w, http.StatusAccepted, "Online", true)
		IsOnline.Store(true)
	} else {
		w.Header().Set("Content-Type", "application/json")
		Response(w, http.StatusAccepted, "Offline", false)
		IsOnline.Store(false)
	}
}

func startHealth(targetURL string, interval time.Duration) {
	client := &http.Client{Timeout: 2 * time.Second}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		resp, err := client.Get(targetURL + "/")
		if err != nil || resp.StatusCode != http.StatusOK {
			IsOnline.Store(false)
			continue
		}
		resp.Body.Close()
		IsOnline.Store(true)
	}
}
