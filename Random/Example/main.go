package main

import (
	"log"
	"net/http"
)

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Welcome to port 3000 yay"))
	})

	log.Fatal(http.ListenAndServe(":3000", mux))
}
