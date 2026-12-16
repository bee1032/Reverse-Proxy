package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
)

func main() {
	port := "8081"

	if len(os.Args) > 1 {
		port = os.Args[1]
	}

	target, err := url.Parse("http://localhost:3000")
	if err != nil {
		log.Fatal(err)
	}

	proxy := httputil.NewSingleHostReverseProxy(target)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		proxy.ServeHTTP(w, r)
	})

	http.HandleFunc("/example23", func(w http.ResponseWriter, r *http.Request) {
		proxy.ServeHTTP(w, r)
	})

	addr := ":" + port

	log.Printf("Reverse proxy listening on %s", addr)

	log.Fatal(http.ListenAndServe(addr, nil))
}
