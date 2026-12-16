package main

import (
	"Reverse-Proxy/Helpers"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	Helpers.InitResponses()
	Helpers.LoadConfig()

	if err := Helpers.StartBalancers(Helpers.BACKEND_SERVERS); err != nil {
		log.Fatal(err)
	}

	count, err := Helpers.BuildBackends(Helpers.BACKEND_SERVERS, Helpers.NewTransport())
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/info", Helpers.ConnectionsHandler)
	mux.HandleFunc("GET /v1/health/", Helpers.Healthcheck)

	mux.Handle("/", Helpers.TrackConnections(http.HandlerFunc(Helpers.ProxyRequest)))

	log.Printf("Proxy listening on %s with %d backends", Helpers.PROXYPORT, count)

	server := &http.Server{
		Addr:              ":" + Helpers.PROXYPORT,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
