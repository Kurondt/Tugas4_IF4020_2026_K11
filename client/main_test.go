package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestFrontendRoutes(t *testing.T) {
	const index = "<!doctype html><div id=app></div>"
	const script = "console.log('app')"
	app := ClientApp{serverURL: "http://localhost:8080"}
	handler := app.routes(fstest.MapFS{
		"index.html":    {Data: []byte(index)},
		"assets/app.js": {Data: []byte(script)},
	})

	for _, check := range []struct {
		path     string
		status   int
		wantBody string
	}{
		{"/", http.StatusOK, index},
		{"/about", http.StatusOK, index},
		{"/assets/app.js", http.StatusOK, script},
		{"/assets/missing", http.StatusNotFound, "404 page not found"},
		{"/favicon.ico", http.StatusNotFound, "404 page not found"},
		{"/local/health", http.StatusOK, `"server_url":"http://localhost:8080"`},
		{"/local/missing", http.StatusNotFound, "404 page not found"},
	} {
		t.Run(check.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, check.path, nil))
			if response.Code != check.status || !strings.Contains(response.Body.String(), check.wantBody) {
				t.Errorf("got %d %q, want %d with %q", response.Code, response.Body, check.status, check.wantBody)
			}
		})
	}
}
