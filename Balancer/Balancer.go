package balancer

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
)

var servers []string

var current atomic.Uint64

func LoadBalancer(w http.ResponseWriter, r *http.Request) {
	index := current.Add(1) - 1
	server := servers[index%uint64(len(servers))]

	target, err := url.Parse(server)
	if err != nil {
		http.Error(w, "Invalid backend URL", http.StatusInternalServerError)
		return
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ServeHTTP(w, r)
}
