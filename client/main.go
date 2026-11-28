package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"tugas4-ckks-store/crypto"
)

type ClientApp struct {
	crypto    crypto.ClientCrypto
	serverURL string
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
			"status":     "ok",
			"service":    "client",
			"server_url": c.serverURL,
		})
	})
	webDir := os.Getenv("WEB_DIR")
	if webDir == "" {
		webDir = "client/web"
	}
	mux.Handle("/", http.FileServer(http.Dir(webDir)))
	return mux
}

func main() {
	port := os.Getenv("CLIENT_PORT")
	if port == "" {
		port = "3000"
	}
	serverURL := os.Getenv("SERVER_URL")
	if serverURL == "" {
		serverURL = "http://localhost:8080"
	}
	app := &ClientApp{
		crypto:    crypto.NewClientCrypto(),
		serverURL: serverURL,
	}
	log.Printf("client listening on :%s (server: %s)", port, serverURL)
	log.Fatal(http.ListenAndServe(":"+port, app.routes()))
}
