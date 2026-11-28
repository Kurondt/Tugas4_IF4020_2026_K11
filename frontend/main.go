package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"tugas4-ckks-store/crypto"
)

type ClientApp struct {
	crypto     crypto.ClientCrypto
	backendURL string
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (c *ClientApp) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /local/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":      "ok",
			"service":     "frontend-client",
			"backend_url": c.backendURL,
		})
	})
	webDir := os.Getenv("WEB_DIR")
	if webDir == "" {
		webDir = "frontend/web"
	}
	mux.Handle("/", http.FileServer(http.Dir(webDir)))
	return mux
}

func main() {
	port := os.Getenv("FRONTEND_PORT")
	if port == "" {
		port = "3000"
	}
	backendURL := os.Getenv("BACKEND_URL")
	if backendURL == "" {
		backendURL = "http://localhost:8080"
	}
	app := &ClientApp{
		crypto:     crypto.NewClientCrypto(),
		backendURL: backendURL,
	}
	log.Printf("frontend client listening on :%s (backend: %s)", port, backendURL)
	log.Fatal(http.ListenAndServe(":"+port, app.routes()))
}
