// Package api serves the browser interface and its local HTTP endpoints.
package api

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"tugas4-ckks-store/client/internal/services"
)

func New(service *services.Service, serverURL, accessToken string) *App {
	return &App{service: service, serverURL: serverURL, accessToken: accessToken}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// Handler returns the HTTP API and the static frontend on the same origin.
func (c *App) Handler(web fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /local/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":     "ok",
			"service":    "client",
			"server_url": c.serverURL,
		})
	})
	mux.HandleFunc("GET /local/profiles", c.localRoute(c.handleProfiles))
	mux.HandleFunc("GET /local/catalog", c.localRoute(c.handleCatalog))
	mux.HandleFunc("GET /local/accounts", c.localRoute(c.handleAccounts))
	mux.HandleFunc("POST /local/accounts/activate", c.localRoute(c.handleActivate))
	mux.HandleFunc("POST /local/accounts/import", c.localRoute(c.handleImport))
	mux.HandleFunc("GET /local/accounts/{user_id}/export", c.localRoute(c.handleExport))
	mux.HandleFunc("GET /local/accounts/{user_id}/balance", c.localRoute(c.handleBalance))
	mux.HandleFunc("GET /local/accounts/{user_id}/transactions", c.localRoute(c.handleTransactions))
	mux.HandleFunc("POST /local/accounts/{user_id}/topup", c.localRoute(c.handleTopup))
	mux.HandleFunc("POST /local/accounts/{user_id}/transact", c.localRoute(c.handleTransact))
	mux.HandleFunc("POST /local/accounts/{user_id}/batch-quote", c.localRoute(c.handleBatchQuote))
	mux.HandleFunc("GET /local/", http.NotFound)

	files := http.FileServerFS(web)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		name := strings.Trim(r.URL.Path, "/")
		if info, err := fs.Stat(web, name); err == nil && !info.IsDir() {
			files.ServeHTTP(w, r)
			return
		}
		if name == "assets" || strings.HasPrefix(name, "assets/") || path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		http.ServeFileFS(w, r, web, "index.html")
	})
	return mux
}
