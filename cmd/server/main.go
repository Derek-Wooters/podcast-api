// Command server runs the podcast search API.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"syscall"
	"time"

	"podcast_api/routes"
	"podcast_api/search"
)

func main() {
	// Only this machine can connect by default; Tailscale forwards to it.
	addr := flag.String("addr", "127.0.0.1:8090", "address to listen on")
	db := flag.String("db", "data/shows.db", "search database")
	logTerms := flag.Bool("log-terms", false, "write what people search for to the log")
	proxy := flag.String("trusted-proxy", "", "another address that may name the caller, such as a container's gateway")
	flag.Parse()

	var proxies []string
	if *proxy != "" {
		if _, err := netip.ParseAddr(*proxy); err != nil {
			log.Fatalf("-trusted-proxy: %v", err)
		}
		proxies = []string{*proxy}
	}
	if err := run(*addr, *db, *logTerms, proxies); err != nil {
		log.Fatal(err)
	}
}

func run(addr, path string, logTerms bool, proxies []string) error {
	s, err := search.Open(path)
	if err != nil {
		return err
	}
	defer s.Close()

	srv := &http.Server{
		Addr:              addr,
		Handler:           routes.New(s, logTerms, proxies...),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Printf("listening on %s", addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
