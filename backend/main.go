package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"tugas4-ckks-store/crypto"
)

type Server struct {
	eval crypto.ServerEvaluator
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "backend"})
	})
	mux.HandleFunc("GET /catalog", s.handleCatalog)
	mux.HandleFunc("POST /activate", s.handleNotImplemented)
	mux.HandleFunc("GET /balance/{user_id}", s.handleNotImplemented)
	mux.HandleFunc("POST /topup", s.handleNotImplemented)
	mux.HandleFunc("POST /transact", s.handleNotImplemented)
	mux.HandleFunc("GET /transactions/{user_id}", s.handleNotImplemented)
	mux.HandleFunc("POST /batch-quote", s.handleNotImplemented)
	return mux
}

func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request) {
	path := os.Getenv("CATALOG_PATH")
	if path == "" {
		path = "config/catalog.json"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load catalog"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleNotImplemented(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "endpoint stub - ready for backend implementation"})
}

func main() {
	port := os.Getenv("BACKEND_PORT")
	if port == "" {
		port = "8080"
	}
	srv := &Server{eval: crypto.NewServerEvaluator()}
	log.Printf("backend listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, srv.routes()))
}
