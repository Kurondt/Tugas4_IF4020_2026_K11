package client_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"tugas4-ckks-store/client/internal/api"
	"tugas4-ckks-store/client/internal/remote"
	"tugas4-ckks-store/client/internal/services"
	"tugas4-ckks-store/client/internal/storage"
	"tugas4-ckks-store/crypto"
)

const repositoryRoot = "../.."

type fixtureTransaction struct {
	ID       string `json:"transaction_id"`
	Metadata string `json:"metadata_ct_b64"`
	Bill     string `json:"bill_ct_b64"`
}

type fixtureAccount struct {
	public  crypto.PublicArtifacts
	balance string
	history []fixtureTransaction
}

type fixtureItem struct {
	ProductID    string `json:"product_id"`
	DiscountCode string `json:"discount_code"`
}

func fixtureStore(t *testing.T) http.Handler {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repositoryRoot, "config", "catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	var catalog remote.Catalog
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}

	evaluator := crypto.NewServerEvaluator()
	accounts := make(map[string]*fixtureAccount)
	var mu sync.Mutex

	mux := http.NewServeMux()
	mux.HandleFunc("GET /catalog", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, catalog)
	})

	mux.HandleFunc("POST /{operation}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-CKKS-Access") != "" {
			t.Error("local access credential was forwarded to the store")
		}
		mu.Lock()
		defer mu.Unlock()

		var fields map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		stringField := func(name string) string {
			var value string
			if err := json.Unmarshal(fields[name], &value); err != nil || value == "" {
				t.Errorf("missing or invalid string field %q", name)
			}
			delete(fields, name)
			return value
		}
		defer func() {
			for field := range fields {
				t.Errorf("unexpected outbound field %q", field)
			}
		}()
		id := stringField("user_id")
		acct := accounts[id]
		switch r.PathValue("operation") {
		case "activate":
			public := crypto.PublicArtifacts{
				ParamsB64: stringField("params_b64"),
				PublicB64: stringField("public_key_b64"),
				RelinB64:  stringField("relin_key_b64"),
			}
			balance := stringField("initial_balance_ct_b64")
			if strings.HasPrefix(id, "unavailable-") {
				w.WriteHeader(http.StatusNotImplemented)
				return
			}
			if acct != nil {
				w.WriteHeader(http.StatusConflict)
				return
			}
			if err := evaluator.ValidateArtifacts(public); err != nil {
				t.Error("invalid activation artifacts:", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if err := evaluator.ValidateCiphertext(public.ParamsB64, balance); err != nil {
				t.Error("invalid initial balance:", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			accounts[id] = &fixtureAccount{public: public, balance: balance, history: []fixtureTransaction{}}
			if strings.HasPrefix(id, "uncertain-") {
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w, "malformed")
				return
			}
			writeJSON(w, http.StatusCreated, fixtureBalance{id, balance})
		case "topup":
			amount := stringField("amount_ct_b64")
			if acct == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			result, err := evaluator.EvalTopup(acct.public, acct.balance, amount)
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			acct.balance = result.BalanceCTB64
			writeJSON(w, http.StatusOK, fixtureBalance{id, acct.balance})
		case "transact":
			productID, discountCode := stringField("product_id"), stringField("discount_code")
			quantity, metadata := stringField("quantity_ct_b64"), stringField("metadata_ct_b64")
			if acct == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			item, rule, ok := lookupCatalog(catalog, productID, discountCode)
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			result, err := evaluator.EvalTransact(acct.public, acct.balance, quantity, item.Price, rule.Rate, rule.FixedCut)
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			acct.balance = result.BalanceCTB64
			record := fixtureTransaction{fmt.Sprintf("tx-%03d", len(acct.history)+1), metadata, result.BillCTB64}
			acct.history = append(acct.history, record)
			writeJSON(w, http.StatusOK, map[string]string{
				"transaction_id": record.ID, "bill_ct_b64": record.Bill, "balance_ct_b64": acct.balance,
			})
		case "batch-quote":
			quantities := stringField("quantities_ct_b64")
			var items []fixtureItem
			decoder := json.NewDecoder(strings.NewReader(string(fields["items"])))
			decoder.DisallowUnknownFields()
			err := decoder.Decode(&items)
			delete(fields, "items")
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if acct == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			lines := make([]crypto.BatchItem, 0, len(items))
			for _, line := range items {
				item, rule, ok := lookupCatalog(catalog, line.ProductID, line.DiscountCode)
				if !ok {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				lines = append(lines, crypto.BatchItem{Price: item.Price, DiscountRate: rule.Rate, FixedCut: rule.FixedCut})
			}
			result, err := evaluator.EvalBatchSIMD(acct.public, quantities, lines)
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"count": result.Count, "bills_ct_b64": result.BillsCTB64})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	getAccount := func(w http.ResponseWriter, r *http.Request, render func(id string, acct *fixtureAccount)) {
		mu.Lock()
		defer mu.Unlock()
		id := r.PathValue("user_id")
		acct := accounts[id]
		if acct == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render(id, acct)
	}
	mux.HandleFunc("GET /balance/{user_id}", func(w http.ResponseWriter, r *http.Request) {
		getAccount(w, r, func(id string, acct *fixtureAccount) {
			writeJSON(w, http.StatusOK, fixtureBalance{id, acct.balance})
		})
	})
	mux.HandleFunc("GET /transactions/{user_id}", func(w http.ResponseWriter, r *http.Request) {
		getAccount(w, r, func(id string, acct *fixtureAccount) {
			writeJSON(w, http.StatusOK, map[string]any{"user_id": id, "transactions": acct.history})
		})
	})
	return mux
}

type clientFixture struct {
	*api.App
	accounts *storage.Store
	profiles crypto.ProfilesFile
}

type fixtureBalance struct {
	UserID     string `json:"user_id"`
	BalanceB64 string `json:"balance_ct_b64"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func lookupCatalog(catalog remote.Catalog, productID, discountCode string) (remote.Product, remote.Discount, bool) {
	for _, item := range catalog.Products {
		if item.ID == productID {
			for _, rule := range catalog.Discounts {
				if rule.Code == discountCode {
					return item, rule, true
				}
			}
			break
		}
	}
	return remote.Product{}, remote.Discount{}, false
}

func fixtureClient(t *testing.T, dir string, store *httptest.Server) *clientFixture {
	t.Helper()
	profiles, err := crypto.LoadProfiles(filepath.Join(repositoryRoot, "config", "ckks_profiles.json"))
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	upstream := remote.New(store.URL, store.Client())
	service := services.New(accounts, upstream, profiles, crypto.NewClientCrypto())
	return &clientFixture{App: api.New(service, store.URL, ""), accounts: accounts, profiles: profiles}
}

// TestBrowserFixture serves the real client and a test store for Playwright.
func TestBrowserFixture(t *testing.T) {
	port := os.Getenv("CKKS_BROWSER_PORT")
	if port == "" {
		t.Skip("started by Playwright")
	}
	upstream := httptest.NewServer(fixtureStore(t))
	defer upstream.Close()
	app := fixtureClient(t, t.TempDir(), upstream)
	web := os.DirFS(filepath.Join(repositoryRoot, "client", "frontend", "dist"))
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		t.Fatal(err)
	}
	service := &http.Server{Handler: app.Handler(web), ReadHeaderTimeout: 5 * time.Second}
	t.Fatal(service.Serve(listener))
}
