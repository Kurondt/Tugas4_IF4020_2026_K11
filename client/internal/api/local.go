package api

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"

	"tugas4-ckks-store/client/internal/services"
)

func (c *App) localRoute(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !isLocalBrowserRequest(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Open the client from its local address."})
			return
		}
		if c.accessToken != "" && subtle.ConstantTimeCompare([]byte(c.accessToken), []byte(r.Header.Get("X-CKKS-Access"))) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Open the access URL printed by the local client."})
			return
		}
		handler(w, r)
	}
}

func isLocalBrowserRequest(r *http.Request) bool {
	if r.Header.Get("X-CKKS-Local") != "1" {
		return false
	}
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	if !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") &&
		strings.EqualFold(parsed.Host, r.Host)
}

func readInput(w http.ResponseWriter, r *http.Request, value any) bool {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, errorResponse{Error: "Send the form as JSON."})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil || decoder.Decode(new(any)) != io.EOF {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "The form contains invalid data."})
		return false
	}
	return true
}

func writeResult(w http.ResponseWriter, status int, value any, problem *services.Problem) {
	if problem != nil {
		writeProblem(w, problem)
		return
	}
	writeJSON(w, status, value)
}

func writeProblem(w http.ResponseWriter, problem *services.Problem) {
	status := http.StatusInternalServerError
	switch problem.Kind {
	case services.InvalidInput:
		status = http.StatusBadRequest
	case services.NotFound:
		status = http.StatusNotFound
	case services.Conflict:
		status = http.StatusConflict
	case services.StoreUnavailable:
		status = http.StatusServiceUnavailable
	case services.StoreFailure:
		status = http.StatusBadGateway
	}
	writeJSON(w, status, errorResponse{Error: problem.Message, Uncertain: problem.Uncertain})
}
