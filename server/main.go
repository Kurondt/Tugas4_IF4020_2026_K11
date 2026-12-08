package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"tugas4-ckks-store/crypto"
)

const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 60 * time.Second
	writeTimeout      = 120 * time.Second
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 15 * time.Second
)

func envOrDefault(key, fallback string) string {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	return val
}

func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

func main() {
	port := envOrDefault("SERVER_PORT", envOrDefault("BACKEND_PORT", "8080"))
	catalogPath := envOrDefault("CATALOG_PATH", "config/catalog.json")
	dbPath := envOrDefault("DB_PATH", "store.db")

	catalog, err := LoadCatalog(catalogPath)
	if err != nil {
		log.Fatalf("load catalog: %v", err)
	}
	store, err := NewStore(dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer store.Close()

	svc := NewStoreService(crypto.NewServerEvaluator(), store, catalog)
	if rawSlots := os.Getenv("MAX_BATCH_SLOTS"); rawSlots != "" {
		slots, err := strconv.Atoi(rawSlots)
		if err != nil || slots <= 0 {
			log.Fatalf("invalid MAX_BATCH_SLOTS: %q", rawSlots)
		}
		svc.maxBatchSlots = slots
	}
	srv := NewServer(svc)
	httpServer := newHTTPServer(":"+port, srv.routes())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("server listening on :%s (db: %s)", port, dbPath)
		errCh <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown error: %v", err)
		}
	}
}
