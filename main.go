package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"

	"github.com/joho/godotenv"
)

type ErrorFormat struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  bool   `json:"status"`
}

type HealthBody struct {
	Status bool `json:"status"`
}

var IsOnline = false

var IsLoadOnline = false

var Mainkey = "hello"

func main() {
	err2 := godotenv.Load()
	if err2 != nil {
		log.Fatal("Error loading .env file")
	}

	targetport := os.Getenv("TARGETPORT")

	target, err := url.Parse(fmt.Sprintf("http://localhost:%s", targetport))
	if err != nil {
		log.Fatal(err)
	}

	port := os.Getenv("PROXYPORT")

	proxy := httputil.NewSingleHostReverseProxy(target)

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Println("Backend connection failed:", err)

		IsOnline = false
		Response(w, http.StatusBadGateway, "Backend server is unavailable", false)
	}

	http.HandleFunc("POST /v1/health/", healthcheck)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if IsOnline == true {
			proxy.ServeHTTP(w, r)
		} else {
			IsOnline = false
			Response(w, http.StatusBadGateway, "Backend server is unavailable", false)
		}
	})

	log.Printf("Proxy listening on %s", port)

	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatal(err)
	}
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
	SecretKey := os.Getenv("SECRETKEY")
	LoadKeyenv := os.Getenv("LOADKEY")

	if Load == "true" {
		if LoadKey == LoadKeyenv {
			IsLoadOnline = true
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

	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		Response(w, http.StatusBadRequest, "Invalid json body", false)
		return
	}

	if TestKey != SecretKey {
		w.Header().Set("Content-Type", "application/json")
		Response(w, http.StatusUnauthorized, "Wrong Key", false)
		return
	}

	if body.Status == true {
		w.Header().Set("Content-Type", "application/json")
		Response(w, http.StatusAccepted, "Online", true)
		IsOnline = true
	} else {
		w.Header().Set("Content-Type", "application/json")
		Response(w, http.StatusAccepted, "Offline", false)
		IsOnline = false
	}
}
