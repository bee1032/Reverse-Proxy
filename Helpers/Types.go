package Helpers

import (
	"net/http/httputil"
	"net/url"
	"sync/atomic"
)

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
