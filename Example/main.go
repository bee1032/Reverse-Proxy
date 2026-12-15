package main

import (
	"log"
	"net/http"
	"strings"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Hello from port 3000!"))
	})
	resp, err := http.Post(
		"http://localhost:8080/v1/health/hello2",
		"application/json",
		strings.NewReader(`{"status":true}`),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()
	http.ListenAndServe(":3000", mux)
}
