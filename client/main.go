package main

import (
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"strings"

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

func (c *ClientApp) routes(web fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /local/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":     "ok",
			"service":    "client",
			"server_url": c.serverURL,
		})
	})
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

func main() {
	port := os.Getenv("CLIENT_PORT")
	if port == "" {
		port = "3000"
	}
	serverURL := os.Getenv("SERVER_URL")
	if serverURL == "" {
		serverURL = "http://localhost:8080"
	}
	webDir := os.Getenv("WEB_DIR")
	if webDir == "" {
		webDir = "client/frontend/dist"
	}
	app := &ClientApp{
		crypto:    crypto.NewClientCrypto(),
		serverURL: serverURL,
	}
	log.Printf("client listening on :%s (server: %s)", port, serverURL)
	log.Fatal(http.ListenAndServe(":"+port, app.routes(os.DirFS(webDir))))
}
