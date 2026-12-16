package Helpers

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
)

var totalRequests atomic.Int64

func TrackConnections(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		totalRequests.Add(1)

		next.ServeHTTP(w, r)
	})
}

func ConnectionsHandler(w http.ResponseWriter, r *http.Request) {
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

func Healthcheck(w http.ResponseWriter, r *http.Request) {
	if anyOnline() {
		Response(w, http.StatusAccepted, "Online", true)
	} else {
		Response(w, http.StatusServiceUnavailable, "Offline", false)
	}
}
