package main

import (
	"log"
	"net/http"
	"strings"
)

func main() {
	mux := http.NewServeMux()

	req, err := http.NewRequest(
		http.MethodPost,
		"http://localhost:8080/v1/health/",
		strings.NewReader(`{"status":true}`),
	)
	if err != nil {
		log.Fatal(err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Key", "hello2")

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		client := &http.Client{}

		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		w.Write([]byte("Request sent!"))
	})

	log.Fatal(http.ListenAndServe(":3000", mux))
}
