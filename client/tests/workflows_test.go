package client_test

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"tugas4-ckks-store/client/internal/services"
	"tugas4-ckks-store/client/internal/storage"
	"tugas4-ckks-store/crypto"
)

func localRequest(t *testing.T, app *clientFixture, method, route string, input any, status int, output any) []byte {
	t.Helper()
	var body []byte
	var err error
	contentType := "application/json"
	if raw, ok := input.([]byte); ok {
		body = raw
		contentType = "application/zip"
	} else if input != nil {
		body, err = json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, "http://localhost/local"+route, bytes.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("X-CKKS-Local", "1")
	w := httptest.NewRecorder()
	app.Handler(fstest.MapFS{}).ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s: status %d, want %d. %s", method, route, w.Code, status, w.Body.String())
	}
	if output != nil {
		if err := json.Unmarshal(w.Body.Bytes(), output); err != nil {
			t.Fatal(err)
		}
	}
	return w.Body.Bytes()
}

func closeTo(t *testing.T, got, want float64) {
	t.Helper()
	if !(math.Abs(got-want) <= 0.01) {
		t.Fatalf("got %.10f, want %.2f ± 0.01", got, want)
	}
}

func checkAmount(t *testing.T, amount services.Amount, want float64) {
	t.Helper()
	closeTo(t, amount.Value, want)
	if !strings.HasSuffix(amount.Preview, "…") || len(amount.Preview) > 42 {
		t.Fatalf("expected a short ciphertext preview, got %q", amount.Preview)
	}
}

func TestClientStoreFlows(t *testing.T) {
	for _, profile := range []string{"profile_a", "profile_b"} {
		t.Run(profile, func(t *testing.T) {
			var catalogUnavailable atomic.Bool
			fixture := fixtureStore(t)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/catalog" && catalogUnavailable.Load() {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				fixture.ServeHTTP(w, r)
			}))
			defer upstream.Close()
			dir := t.TempDir()
			app := fixtureClient(t, dir, upstream)
			response := struct {
				Account storage.AccountInfo `json:"account"`
				Balance services.Amount     `json:"balance"`
			}{}
			alice := "/accounts/alice"
			localRequest(t, app, "POST", "/accounts/activate", map[string]string{"user_id": "alice", "profile": profile}, 201, &response)
			checkAmount(t, response.Balance, 0)
			if response.Account.PendingActivation {
				t.Fatal("activation should be confirmed")
			}
			saved, err := app.accounts.Get("alice")
			if err != nil {
				t.Fatal(err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 {
				t.Fatalf("expected one saved account file: %v, %v", entries, err)
			}
			info, err := entries[0].Info()
			if err != nil || info.Mode().Perm()&0077 != 0 {
				t.Fatalf("saved account file should be private: %v, %v", info, err)
			}

			localRequest(t, app, "POST", alice+"/topup", map[string]float64{"amount": 0.25}, 200, &response)
			checkAmount(t, response.Balance, 0.25)
			localRequest(t, app, "POST", alice+"/topup", map[string]float64{"amount": 99999.75}, 200, &response)
			checkAmount(t, response.Balance, 100000)
			localRequest(t, app, "POST", alice+"/topup", map[string]float64{"amount": -1}, 400, nil)

			order := services.OrderLine{ProductID: "PRD-001", DiscountCode: "COMBO10", Quantity: 2}
			var purchase struct {
				Bill    services.Amount `json:"bill"`
				Balance services.Amount `json:"balance"`
			}
			localRequest(t, app, "POST", alice+"/transact", order, 200, &purchase)
			checkAmount(t, purchase.Bill, 22000)
			checkAmount(t, purchase.Balance, 78000)
			localRequest(t, app, "POST", alice+"/topup", map[string]float64{"amount": 100000000}, 400, nil)
			localRequest(t, app, "POST", alice+"/topup", map[string]float64{
				"amount": app.profiles.Profiles[profile].ClientMaxAbs,
			}, 400, nil)
			localRequest(t, app, "POST", alice+"/transact", services.OrderLine{ProductID: "PRD-001", DiscountCode: "NONE", Quantity: 10000}, 400, nil)
			if profile == "profile_a" {
				items := make([]services.OrderLine, 400)
				for i := range items {
					items[i] = services.OrderLine{ProductID: "PRD-001", DiscountCode: "NONE", Quantity: 1}
				}
				localRequest(t, app, "POST", alice+"/batch-quote", map[string]any{"items": items}, 400, nil)
			}

			for _, size := range []int{2, 8} {
				items := make([]services.OrderLine, size)
				for i := range items {
					items[i] = order
					if i%2 == 1 {
						items[i] = services.OrderLine{ProductID: "PRD-002", DiscountCode: "NONE", Quantity: 1}
					}
				}
				var quotes struct {
					Bills   []float64 `json:"bills"`
					Preview string    `json:"preview"`
				}
				localRequest(t, app, "POST", alice+"/batch-quote", map[string]any{"items": items}, 200, &quotes)
				if len(quotes.Bills) != size || !strings.HasSuffix(quotes.Preview, "…") {
					t.Fatalf("wanted %d results and a shared preview, got %+v", size, quotes)
				}
				for i, bill := range quotes.Bills {
					want := 22000.0
					if i%2 == 1 {
						want = 25000
					}
					closeTo(t, bill, want)
				}
			}
			localRequest(t, app, "GET", alice+"/balance", nil, 200, &response)
			checkAmount(t, response.Balance, 78000)

			var history []services.Transaction
			localRequest(t, app, "GET", alice+"/transactions", nil, 200, &history)
			if len(history) != 1 || history[0].Details == nil || history[0].Bill == nil {
				t.Fatalf("expected one readable purchase, got %+v", history)
			}
			record := history[0]
			if record.Details.Product != "Strawberry Cake" || record.Details.Discount != "COMBO10" {
				t.Fatalf("incorrect metadata: %+v", record.Details)
			}
			closeTo(t, record.Details.Quantity, 2)
			checkAmount(t, *record.Bill, 22000)

			catalogUnavailable.Store(true)
			localRequest(t, app, "GET", alice+"/transactions", nil, 200, &history)
			catalogUnavailable.Store(false)
			if len(history) != 1 || history[0].Details == nil || history[0].Bill == nil ||
				history[0].Details.Product != "Product #1" || history[0].Details.Discount != "Discount #3" {
				t.Fatalf("history should fall back to decrypted IDs: %+v", history)
			}
			checkAmount(t, *history[0].Bill, 22000)

			restarted := fixtureClient(t, dir, upstream)
			localRequest(t, restarted, "GET", alice+"/balance", nil, 200, &response)
			checkAmount(t, response.Balance, 78000)
			archive := localRequest(t, restarted, "GET", alice+"/export", nil, 200, nil)
			newClient := fixtureClient(t, t.TempDir(), upstream)
			localRequest(t, newClient, "POST", "/accounts/import", []byte("not a ZIP"), 400, nil)
			localRequest(t, newClient, "POST", "/accounts/activate", map[string]string{"user_id": "alice", "profile": profile}, 409, nil)
			localRequest(t, newClient, "POST", "/accounts/import", archive, 200, nil)
			reloaded, err := newClient.accounts.Get("alice")
			if err != nil || reloaded.Keys != saved.Keys {
				t.Fatal("backup did not restore the exact keys")
			}
			localRequest(t, newClient, "GET", alice+"/transactions", nil, 200, &history)
			if len(history) != 1 || history[0].Bill == nil {
				t.Fatal("restored keys did not recover the history")
			}

			localRequest(t, restarted, "POST", "/accounts/activate", map[string]string{"user_id": "bob", "profile": profile}, 201, &response)
			bob, err := restarted.accounts.Get("bob")
			if err != nil || bob.Keys.SecretB64 == saved.Keys.SecretB64 {
				t.Fatal("accounts did not get distinct keys")
			}
			conflict := saved
			conflict.Keys = bob.Keys
			conflictingArchive, err := storage.EncodeBackup(conflict)
			if err != nil {
				t.Fatal(err)
			}
			localRequest(t, newClient, "POST", "/accounts/import", conflictingArchive, 409, nil)

			order.Quantity = 8
			localRequest(t, newClient, "POST", alice+"/transact", order, 200, &purchase)
			checkAmount(t, purchase.Bill, 89500)
			checkAmount(t, purchase.Balance, -11500)
			localRequest(t, restarted, "GET", "/accounts/bob/balance", nil, 200, &response)
			checkAmount(t, response.Balance, 0)
		})
	}
}

func TestActivationRecovery(t *testing.T) {
	upstream := httptest.NewServer(fixtureStore(t))
	defer upstream.Close()
	app := fixtureClient(t, t.TempDir(), upstream)
	for _, id := range []string{"uncertain-alice", "unavailable-bob"} {
		status := http.StatusBadGateway
		if strings.HasPrefix(id, "unavailable") {
			status = http.StatusServiceUnavailable
		}
		localRequest(t, app, "POST", "/accounts/activate", map[string]string{"user_id": id}, status, nil)
		saved, err := app.accounts.Get(id)
		if err != nil || !saved.PendingActivation || saved.Keys.SecretB64 == "" {
			t.Fatal("an activation without confirmation must retain the generated keys")
		}
	}

	var reconciled struct {
		Account storage.AccountInfo `json:"account"`
	}
	localRequest(t, app, "GET", "/accounts/uncertain-alice/balance", nil, 200, &reconciled)
	if reconciled.Account.PendingActivation {
		t.Fatal("pending account was not reconciled after the balance check")
	}
	localRequest(t, app, "GET", "/accounts/unavailable-bob/balance", nil, 404, nil)
	localRequest(t, app, "GET", "/accounts/unknown/balance", nil, 404, nil)

	backup := localRequest(t, app, "GET", "/accounts/unavailable-bob/export", nil, 200, nil)
	newClient := fixtureClient(t, t.TempDir(), upstream)
	localRequest(t, newClient, "POST", "/accounts/import", backup, 200, nil)
	pending, err := newClient.accounts.Get("unavailable-bob")
	if err != nil || !pending.PendingActivation || pending.InitialBalance == "" {
		t.Fatal("backup did not restore the pending activation")
	}
	localRequest(t, newClient, "POST", "/accounts/activate", map[string]string{"user_id": "unavailable-bob"}, 503, nil)
	retried, err := newClient.accounts.Get("unavailable-bob")
	if err != nil || retried.Keys != pending.Keys || retried.InitialBalance != pending.InitialBalance {
		t.Fatal("retry did not reuse the saved activation")
	}

	saved, err := app.accounts.Get("uncertain-alice")
	if err != nil {
		t.Fatal(err)
	}
	another, err := crypto.NewClientCrypto().GenerateKeys(app.profiles.Profiles[saved.Profile])
	if err != nil {
		t.Fatal(err)
	}
	saved.Keys.RelinB64 = another.RelinB64
	badBackup, err := storage.EncodeBackup(saved)
	if err != nil {
		t.Fatal(err)
	}
	localRequest(t, app, "POST", "/accounts/import", badBackup, 400, nil)
}
