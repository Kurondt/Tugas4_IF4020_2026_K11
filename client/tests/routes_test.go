package client_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"tugas4-ckks-store/client/internal/api"
	"tugas4-ckks-store/client/internal/services"
	"tugas4-ckks-store/client/internal/storage"
	"tugas4-ckks-store/crypto"
)

func TestFrontendRoutes(t *testing.T) {
	const index = "<!doctype html><div id=app></div>"
	const script = "console.log('app')"
	app := api.New(nil, "http://localhost:8080", "")
	handler := app.Handler(fstest.MapFS{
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

func TestClientAccessToken(t *testing.T) {
	accounts, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := services.New(accounts, nil, crypto.ProfilesFile{}, crypto.NewClientCrypto())
	app := api.New(svc, "http://localhost:8080", "fixture-token")
	handler := app.Handler(fstest.MapFS{})
	for _, check := range []struct {
		token string
		want  int
	}{{"", 401}, {"incorrect", 401}, {"fixture-token", 200}} {
		r := httptest.NewRequest(http.MethodGet, "http://localhost/local/accounts", nil)
		r.Header.Set("X-CKKS-Local", "1")
		r.Header.Set("X-CKKS-Access", check.token)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != check.want {
			t.Fatalf("access returned %d, want %d", w.Code, check.want)
		}
	}
}

func TestClientLocalBoundary(t *testing.T) {
	handler := api.New(nil, "http://localhost:8080", "").Handler(fstest.MapFS{})

	for _, check := range []struct{ host, origin, header string }{
		{"localhost", "", ""},
		{"localhost", "https://outside.example", "1"},
		{"outside.example", "", "1"},
	} {
		r := httptest.NewRequest("GET", "http://"+check.host+"/local/accounts/uncertain-alice/export", nil)
		r.Header.Set("Origin", check.origin)
		r.Header.Set("X-CKKS-Local", check.header)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatalf("backup was accessible with request identity %+v", check)
		}
	}

}
