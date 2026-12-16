package main

import (
	"Reverse-Proxy/Helpers"
	engine "Reverse-Proxy/Security"
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/time/rate"
)

type filterWriter struct{}

func (filterWriter) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("TLS handshake error")) {
		return len(p), nil
	}
	return os.Stderr.Write(p)
}

func main() {
	Helpers.InitResponses()
	Helpers.LoadConfig()

	//  Not used for now -- bee 4:17 PM 12/16/26
	//	sds.RegisterStorage()

	if err := Helpers.StartBalancers(Helpers.BACKEND_SERVERS); err != nil {
		log.Fatal(err)
	}

	count, err := Helpers.BuildBackends(Helpers.BACKEND_SERVERS, Helpers.NewTransport())
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()

	limiter := engine.NewRateLimiter(rate.Limit(2), 5)

	limiter.Cleanup(5*time.Minute, 10*time.Minute)

	wrappedMux := limiter.Middleware(mux)

	mux.HandleFunc("GET /v1/info", Helpers.ConnectionsHandler)
	mux.HandleFunc("GET /v1/health/", Helpers.Healthcheck)

	mux.Handle("/", Helpers.TrackConnections(http.HandlerFunc(Helpers.ProxyRequest)))

	log.Printf("Proxy listening on %s with %d backends", Helpers.PROXYPORT, count)

	server := &http.Server{
		Addr:              ":" + Helpers.PROXYPORT,
		Handler:           wrappedMux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          log.New(filterWriter{}, "", log.LstdFlags),
	}

	go func() {
		if err := server.ListenAndServeTLS("localhost+1.pem", "localhost+1-key.pem"); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	log.Println("Shutting down...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Println("Forced shutdown:", err)
	}

	log.Println("Stopped")
}
