// Package app configures and starts the local CKKS client.
package app

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tugas4-ckks-store/client/internal/api"
	"tugas4-ckks-store/client/internal/remote"
	"tugas4-ckks-store/client/internal/services"
	"tugas4-ckks-store/client/internal/storage"
	"tugas4-ckks-store/crypto"
)

// Run loads the local configuration and serves the browser client until HTTP serving stops.
func Run(logger *log.Logger) error {
	host := envOr("CLIENT_HOST", "127.0.0.1")
	port := envOr("CLIENT_PORT", "3000")
	webDir := envOr("WEB_DIR", "client/frontend/dist")

	storeURL, err := parseStoreURL(envOr("SERVER_URL", "http://localhost:8080"))
	if err != nil {
		return err
	}
	profiles, err := crypto.LoadProfiles(envOr("CKKS_PROFILES_PATH", filepath.Join("config", "ckks_profiles.json")))
	if err != nil {
		return err
	}
	dir, err := accountDirectory()
	if err != nil {
		return err
	}
	accounts, err := storage.Open(dir)
	if err != nil {
		return err
	}

	token, err := accessToken(host)
	if err != nil {
		return err
	}
	if token != "" {
		logger.Printf("Open http://localhost:%s/#access_token=%s to connect this browser tab", port, token)
	}
	storeClient := &http.Client{
		Timeout: 45 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	upstream := remote.New(storeURL, storeClient)
	service := services.New(accounts, upstream, profiles, crypto.NewClientCrypto())
	localAPI := api.New(service, storeURL, token)
	server := &http.Server{
		Addr:              net.JoinHostPort(host, port),
		Handler:           localAPI.Handler(os.DirFS(webDir)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	logger.Printf("client listening on %s (server: %s)", server.Addr, storeURL)
	return server.ListenAndServe()
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func parseStoreURL(raw string) (string, error) {
	storeURL, err := url.Parse(raw)
	if err != nil || (storeURL.Scheme != "http" && storeURL.Scheme != "https") ||
		storeURL.Host == "" || storeURL.User != nil || storeURL.RawQuery != "" || storeURL.Fragment != "" {
		return "", errors.New("SERVER_URL must be an HTTP or HTTPS store address")
	}
	return strings.TrimRight(storeURL.String(), "/"), nil
}

func accountDirectory() (string, error) {
	if dir := os.Getenv("CLIENT_DATA_DIR"); dir != "" {
		return dir, nil
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "ckks-store", "accounts"), nil
}

func accessToken(host string) (string, error) {
	ip := net.ParseIP(host)
	if strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback()) {
		return "", nil
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(secret[:]), nil
}
