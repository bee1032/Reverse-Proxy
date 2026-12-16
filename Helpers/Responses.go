package Helpers

import (
	"embed"
	"encoding/json"
	"log"
	"net/http"
	"strings"
)

//go:embed fallback
var fallbackFiles embed.FS

var unavailableBody []byte
var fallbackPage []byte

func InitResponses() {
	var err error
	unavailableBody, err = json.Marshal(ErrorFormat{
		Code:    http.StatusBadGateway,
		Message: "Backend server is unavailable",
		Status:  false,
	})

	if err != nil {
		log.Fatal(err)
	}

	fallbackPage, err = fallbackFiles.ReadFile("fallback/index.html")
	if err != nil {
		log.Fatal(err)
	}
}

func WriteUnavailable(w http.ResponseWriter, r *http.Request) {
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write(fallbackPage)
		return
	}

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
