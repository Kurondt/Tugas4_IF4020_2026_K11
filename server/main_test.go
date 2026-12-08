package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"tugas4-ckks-store/crypto"
)

type testEnv struct {
	svc     *StoreService
	server  *Server
	handler http.Handler
	store   *Store
	catalog *Catalog
	client  crypto.ClientCrypto
	dbPath  string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	return newTestEnvWithDB(t, dbPath, crypto.NewServerEvaluator())
}

func newTestEnvWithDB(t *testing.T, dbPath string, eval crypto.ServerEvaluator) *testEnv {
	t.Helper()
	catalog, err := LoadCatalog("../config/catalog.json")
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	svc := NewStoreService(eval, store, catalog)
	srv := NewServer(svc)
	return &testEnv{
		svc:     svc,
		server:  srv,
		handler: srv.routes(),
		store:   store,
		catalog: catalog,
		client:  crypto.NewClientCrypto(),
		dbPath:  dbPath,
	}
}

func (e *testEnv) doJSON(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request: %v", err)
		}
	}
	return e.doRaw(t, method, path, buf.Bytes())
}

func (e *testEnv) doRaw(t *testing.T, method, path string, raw []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

var (
	testProfilesMu    sync.Mutex
	testProfilesCache *crypto.ProfilesFile
	testKeysCache     = make(map[string]crypto.KeyBundle)
)

func testKeysForProfile(t *testing.T, client crypto.ClientCrypto, profileName string) crypto.KeyBundle {
	t.Helper()
	testProfilesMu.Lock()
	defer testProfilesMu.Unlock()
	if testProfilesCache == nil {
		pf, err := crypto.LoadProfiles("../config/ckks_profiles.json")
		if err != nil {
			t.Fatalf("load ckks profiles: %v", err)
		}
		testProfilesCache = &pf
	}
	if kb, ok := testKeysCache[profileName]; ok {
		return kb
	}
	prof, err := testProfilesCache.ProfileByName(profileName)
	if err != nil {
		t.Fatalf("lookup profile %s: %v", profileName, err)
	}
	kb, err := client.GenerateKeys(prof)
	if err != nil {
		t.Fatalf("generate keys for %s: %v", profileName, err)
	}
	testKeysCache[profileName] = kb
	return kb
}

func (e *testEnv) activateUser(t *testing.T, userID, profileName string) crypto.KeyBundle {
	t.Helper()
	keys := testKeysForProfile(t, e.client, profileName)
	zeroCT, err := e.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 0)
	if err != nil {
		t.Fatalf("encrypt zero: %v", err)
	}
	rec := e.doJSON(t, http.MethodPost, "/activate", activateRequest{
		UserID:              userID,
		ParamsB64:           keys.ParamsB64,
		PublicKeyB64:        keys.PublicB64,
		RelinKeyB64:         keys.RelinB64,
		InitialBalanceCTB64: zeroCT,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("activate %s failed: status=%d body=%s", userID, rec.Code, rec.Body.String())
	}
	return keys
}

func (e *testEnv) topupUser(t *testing.T, userID string, keys crypto.KeyBundle, amount float64) balanceResponse {
	t.Helper()
	ct, err := e.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, amount)
	if err != nil {
		t.Fatalf("encrypt topup: %v", err)
	}
	rec := e.doJSON(t, http.MethodPost, "/topup", topupRequest{
		UserID:      userID,
		AmountCTB64: ct,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("topup %s failed: status=%d body=%s", userID, rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Eval-Time-Ns") == "" {
		t.Fatal("expected X-Eval-Time-Ns header on topup response")
	}
	var resp balanceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode topup response: %v", err)
	}
	return resp
}

func (e *testEnv) transactUser(t *testing.T, userID string, keys crypto.KeyBundle, productID, discountCode string, qty float64) transactResponse {
	t.Helper()
	p, ok := e.catalog.FindProduct(productID)
	if !ok {
		t.Fatalf("unknown product %s", productID)
	}
	d, ok := e.catalog.FindDiscount(discountCode)
	if !ok {
		t.Fatalf("unknown discount %s", discountCode)
	}
	qtyCT, err := e.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, qty)
	if err != nil {
		t.Fatalf("encrypt qty: %v", err)
	}
	metaCT, err := e.client.EncryptVector(keys.ParamsB64, keys.PublicB64, []float64{float64(p.NumID), qty, float64(d.NumID)})
	if err != nil {
		t.Fatalf("encrypt metadata: %v", err)
	}
	rec := e.doJSON(t, http.MethodPost, "/transact", transactRequest{
		UserID:        userID,
		ProductID:     productID,
		DiscountCode:  discountCode,
		QuantityCTB64: qtyCT,
		MetadataCTB64: metaCT,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("transact %s failed: status=%d body=%s", userID, rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Eval-Time-Ns") == "" {
		t.Fatal("expected X-Eval-Time-Ns header on transact response")
	}
	var resp transactResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode transact response: %v", err)
	}
	return resp
}

func assertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %f, want %f (tol %g)", label, got, want, tol)
	}
}

func TestHealthAndCatalog(t *testing.T) {
	env := newTestEnv(t)

	rec := env.doJSON(t, http.MethodGet, "/health", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", rec.Code)
	}
	var health map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if health["status"] != "ok" || health["service"] != "server" {
		t.Fatalf("unexpected health body: %v", health)
	}

	catRec := env.doJSON(t, http.MethodGet, "/catalog", nil)
	if catRec.Code != http.StatusOK {
		t.Fatalf("catalog status = %d, want 200", catRec.Code)
	}
	var cat Catalog
	if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}
	if len(cat.Products) != 4 || len(cat.Discounts) != 4 {
		t.Fatalf("unexpected catalog counts: products=%d discounts=%d", len(cat.Products), len(cat.Discounts))
	}
}

func TestLoadCatalogValidation(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"invalid_json", `{not json`},
		{"no_products", `{"products":[],"discounts":[]}`},
		{"negative_price", `{"products":[{"id":"P1","num_id":1,"name":"A","price":-1}],"discounts":[]}`},
		{"dup_product", `{"products":[{"id":"P1","num_id":1,"name":"A","price":10},{"id":"P1","num_id":2,"name":"B","price":20}],"discounts":[]}`},
		{"dup_product_num_id", `{"products":[{"id":"P1","num_id":1,"name":"A","price":10},{"id":"P2","num_id":1,"name":"B","price":20}],"discounts":[]}`},
		{"bad_discount_rate", `{"products":[{"id":"P1","num_id":1,"name":"A","price":10}],"discounts":[{"code":"D1","num_id":1,"rate":1.5,"fixed_cut":0}]}`},
		{"dup_discount", `{"products":[{"id":"P1","num_id":1,"name":"A","price":10}],"discounts":[{"code":"D1","num_id":1,"rate":0.1,"fixed_cut":0},{"code":"D1","num_id":2,"rate":0.2,"fixed_cut":0}]}`},
		{"dup_discount_num_id", `{"products":[{"id":"P1","num_id":1,"name":"A","price":10}],"discounts":[{"code":"D1","num_id":1,"rate":0.1,"fixed_cut":0},{"code":"D2","num_id":1,"rate":0.2,"fixed_cut":0}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "catalog.json")
			if err := os.WriteFile(p, []byte(tc.body), 0o600); err != nil {
				t.Fatalf("write catalog: %v", err)
			}
			if _, err := LoadCatalog(p); err == nil {
				t.Fatalf("expected LoadCatalog to fail for %s", tc.name)
			}
		})
	}
	if _, err := LoadCatalog(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("expected error for missing catalog file")
	}
}

func TestU01ActivateAndCheckBalance(t *testing.T) {
	env := newTestEnv(t)
	keys := env.activateUser(t, "alice", "profile_a")

	rec := env.doJSON(t, http.MethodGet, "/balance/alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("balance status = %d, want 200", rec.Code)
	}
	var bal balanceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &bal); err != nil {
		t.Fatalf("decode balance: %v", err)
	}
	if bal.UserID != "alice" {
		t.Fatalf("user_id = %q, want alice", bal.UserID)
	}
	got, err := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, bal.BalanceCTB64)
	if err != nil {
		t.Fatalf("decrypt balance: %v", err)
	}
	assertNear(t, "initial balance", got, 0, 1e-2)

	env.topupUser(t, "alice", keys, 5000)
	zeroCT, _ := env.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 0)
	dupRec := env.doJSON(t, http.MethodPost, "/activate", activateRequest{
		UserID:              "alice",
		ParamsB64:           keys.ParamsB64,
		PublicKeyB64:        keys.PublicB64,
		RelinKeyB64:         keys.RelinB64,
		InitialBalanceCTB64: zeroCT,
	})
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("duplicate activate status = %d, want 409", dupRec.Code)
	}

	afterRec := env.doJSON(t, http.MethodGet, "/balance/alice", nil)
	var afterBal balanceResponse
	_ = json.Unmarshal(afterRec.Body.Bytes(), &afterBal)
	gotAfter, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, afterBal.BalanceCTB64)
	assertNear(t, "balance after rejected duplicate activate", gotAfter, 5000, 1e-2)
}

func TestU02PersistenceAcrossRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "persist.db")
	env1 := newTestEnvWithDB(t, dbPath, crypto.NewServerEvaluator())

	keys := env1.activateUser(t, "alice", "profile_a")
	env1.topupUser(t, "alice", keys, 100000)
	txResp := env1.transactUser(t, "alice", keys, "PRD-001", "COMBO10", 2)

	if err := env1.store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	env2 := newTestEnvWithDB(t, dbPath, crypto.NewServerEvaluator())

	balRec := env2.doJSON(t, http.MethodGet, "/balance/alice", nil)
	if balRec.Code != http.StatusOK {
		t.Fatalf("balance after restart status = %d, want 200", balRec.Code)
	}
	var bal balanceResponse
	_ = json.Unmarshal(balRec.Body.Bytes(), &bal)
	gotBal, err := env2.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, bal.BalanceCTB64)
	if err != nil {
		t.Fatalf("decrypt persisted balance: %v", err)
	}
	assertNear(t, "persisted balance", gotBal, 78000, 1e-2)

	histRec := env2.doJSON(t, http.MethodGet, "/transactions/alice", nil)
	if histRec.Code != http.StatusOK {
		t.Fatalf("transactions after restart status = %d, want 200", histRec.Code)
	}
	var hist transactionsResponse
	_ = json.Unmarshal(histRec.Body.Bytes(), &hist)
	if len(hist.Transactions) != 1 || hist.Transactions[0].TransactionID != txResp.TransactionID {
		t.Fatalf("unexpected persisted history: %+v", hist.Transactions)
	}
	bill, _ := env2.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, hist.Transactions[0].BillCTB64)
	assertNear(t, "persisted bill", bill, 22000, 1e-2)

	meta, _ := env2.client.DecryptVector(keys.ParamsB64, keys.SecretB64, hist.Transactions[0].MetadataCTB64, 3)
	assertNear(t, "meta product", meta[0], 1, 1e-2)
	assertNear(t, "meta qty", meta[1], 2, 1e-2)
	assertNear(t, "meta discount", meta[2], 3, 1e-2)

	topResp := env2.topupUser(t, "alice", keys, 2000)
	afterTop, _ := env2.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, topResp.BalanceCTB64)
	assertNear(t, "balance after post-restart topup", afterTop, 80000, 1e-2)
}

func TestU03MultiUserIsolation(t *testing.T) {
	env := newTestEnv(t)
	aliceKeys := env.activateUser(t, "alice", "profile_a")
	bobKeys := env.activateUser(t, "bob", "profile_b")

	env.topupUser(t, "alice", aliceKeys, 50000)
	env.topupUser(t, "bob", bobKeys, 12000)
	env.transactUser(t, "alice", aliceKeys, "PRD-001", "NONE", 2)

	bobBalRec := env.doJSON(t, http.MethodGet, "/balance/bob", nil)
	var bobBal balanceResponse
	_ = json.Unmarshal(bobBalRec.Body.Bytes(), &bobBal)
	gotBob, _ := env.client.DecryptScalar(bobKeys.ParamsB64, bobKeys.SecretB64, bobBal.BalanceCTB64)
	assertNear(t, "bob balance", gotBob, 12000, 1e-2)

	bobHistRec := env.doJSON(t, http.MethodGet, "/transactions/bob", nil)
	if !bytes.Contains(bobHistRec.Body.Bytes(), []byte(`"transactions":[]`)) {
		t.Fatalf("expected empty JSON array for bob transactions, got %s", bobHistRec.Body.String())
	}

	aliceBalRec := env.doJSON(t, http.MethodGet, "/balance/alice", nil)
	var aliceBal balanceResponse
	_ = json.Unmarshal(aliceBalRec.Body.Bytes(), &aliceBal)
	gotAlice, _ := env.client.DecryptScalar(aliceKeys.ParamsB64, aliceKeys.SecretB64, aliceBal.BalanceCTB64)
	assertNear(t, "alice balance", gotAlice, 25000, 1e-2)

	wrongVal, wrongErr := env.client.DecryptScalar(bobKeys.ParamsB64, bobKeys.SecretB64, aliceBal.BalanceCTB64)
	if wrongErr == nil && math.Abs(wrongVal-25000) <= 1.0 {
		t.Fatalf("bob secret key unexpectedly recovered alice balance: %f", wrongVal)
	}
}

func TestU04RepeatedTopupIntegerAndDecimal(t *testing.T) {
	env := newTestEnv(t)
	keys := env.activateUser(t, "alice", "profile_a")

	amounts := []float64{10000, 250.5, 99.25, 0.25}
	running := 0.0
	for _, amt := range amounts {
		running += amt
		resp := env.topupUser(t, "alice", keys, amt)
		got, err := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, resp.BalanceCTB64)
		if err != nil {
			t.Fatalf("decrypt balance: %v", err)
		}
		assertNear(t, "running topup balance", got, running, 1e-2)
	}
}

func TestU05TransactDiscountsAndHistory(t *testing.T) {
	env := newTestEnv(t)
	keys := env.activateUser(t, "alice", "profile_a")
	env.topupUser(t, "alice", keys, 200000)

	steps := []struct {
		productID    string
		discountCode string
		qty          float64
		wantBill     float64
		wantBal      float64
		wantProdNum  float64
		wantDiscNum  float64
	}{
		{"PRD-001", "NONE", 2, 25000, 175000, 1, 0},
		{"PRD-002", "DISC10", 1, 22500, 152500, 2, 1},
		{"PRD-003", "CUT500", 2, 35500, 117000, 3, 2},
		{"PRD-001", "COMBO10", 2, 22000, 95000, 1, 3},
	}

	txIDs := make([]string, 0, len(steps))
	for _, st := range steps {
		resp := env.transactUser(t, "alice", keys, st.productID, st.discountCode, st.qty)
		if resp.TransactionID == "" {
			t.Fatal("expected non-empty transaction_id")
		}
		txIDs = append(txIDs, resp.TransactionID)
		bill, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, resp.BillCTB64)
		bal, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, resp.BalanceCTB64)
		assertNear(t, "bill", bill, st.wantBill, 1e-2)
		assertNear(t, "balance", bal, st.wantBal, 1e-2)
	}

	histRec := env.doJSON(t, http.MethodGet, "/transactions/alice", nil)
	if histRec.Code != http.StatusOK {
		t.Fatalf("transactions status = %d, want 200", histRec.Code)
	}
	var hist transactionsResponse
	_ = json.Unmarshal(histRec.Body.Bytes(), &hist)
	if len(hist.Transactions) != len(steps) {
		t.Fatalf("transaction count = %d, want %d", len(hist.Transactions), len(steps))
	}
	for i, st := range steps {
		rec := hist.Transactions[i]
		if rec.TransactionID != txIDs[i] {
			t.Fatalf("tx[%d] id = %s, want %s", i, rec.TransactionID, txIDs[i])
		}
		bill, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, rec.BillCTB64)
		assertNear(t, "history bill", bill, st.wantBill, 1e-2)
		meta, _ := env.client.DecryptVector(keys.ParamsB64, keys.SecretB64, rec.MetadataCTB64, 3)
		assertNear(t, "history prod num", meta[0], st.wantProdNum, 1e-2)
		assertNear(t, "history qty", meta[1], st.qty, 1e-2)
		assertNear(t, "history disc num", meta[2], st.wantDiscNum, 1e-2)
	}

	pageRec := env.doJSON(t, http.MethodGet, "/transactions/alice?limit=2&offset=1", nil)
	if pageRec.Code != http.StatusOK {
		t.Fatalf("paginated status = %d, want 200", pageRec.Code)
	}
	var paged transactionsResponse
	_ = json.Unmarshal(pageRec.Body.Bytes(), &paged)
	if len(paged.Transactions) != 2 || paged.Transactions[0].TransactionID != txIDs[1] || paged.Transactions[1].TransactionID != txIDs[2] {
		t.Fatalf("unexpected paginated transactions: %+v", paged.Transactions)
	}

	offsetOnlyRec := env.doJSON(t, http.MethodGet, "/transactions/alice?offset=3", nil)
	var offsetOnly transactionsResponse
	_ = json.Unmarshal(offsetOnlyRec.Body.Bytes(), &offsetOnly)
	if len(offsetOnly.Transactions) != 1 || offsetOnly.Transactions[0].TransactionID != txIDs[3] {
		t.Fatalf("unexpected offset-only transactions: %+v", offsetOnly.Transactions)
	}

	badPage := env.doJSON(t, http.MethodGet, "/transactions/alice?limit=-1", nil)
	if badPage.Code != http.StatusBadRequest {
		t.Fatalf("negative limit status = %d, want 400", badPage.Code)
	}
	badOffset := env.doJSON(t, http.MethodGet, "/transactions/alice?offset=abc", nil)
	if badOffset.Code != http.StatusBadRequest {
		t.Fatalf("non-int offset status = %d, want 400", badOffset.Code)
	}
}

func TestU06InsufficientBalanceAllowsNegative(t *testing.T) {
	env := newTestEnv(t)
	keys := env.activateUser(t, "alice", "profile_a")
	env.topupUser(t, "alice", keys, 10000)

	resp := env.transactUser(t, "alice", keys, "PRD-004", "NONE", 1)
	bill, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, resp.BillCTB64)
	bal, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, resp.BalanceCTB64)
	assertNear(t, "bill", bill, 45000, 1e-2)
	assertNear(t, "negative balance", bal, -35000, 1e-2)

	checkRec := env.doJSON(t, http.MethodGet, "/balance/alice", nil)
	var checkBal balanceResponse
	_ = json.Unmarshal(checkRec.Body.Bytes(), &checkBal)
	persisted, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, checkBal.BalanceCTB64)
	assertNear(t, "persisted negative balance", persisted, -35000, 1e-2)
}

func TestU08InvalidPayloadsLeaveStateUnchanged(t *testing.T) {
	env := newTestEnv(t)
	keys := env.activateUser(t, "alice", "profile_a")
	initial := env.topupUser(t, "alice", keys, 50000)

	corruptB64 := base64.StdEncoding.EncodeToString([]byte("corrupt-binary-not-ct"))
	validCT, _ := env.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 2)

	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"activate_bad_json", http.MethodPost, "/activate", `{bad`},
		{"activate_unknown_secret_key", http.MethodPost, "/activate", `{"user_id":"eve","params_b64":"YWJj","public_key_b64":"YWJj","relin_key_b64":"YWJj","initial_balance_ct_b64":"` + validCT + `","secret_key_b64":"YWJj"}`},
		{"activate_bad_base64", http.MethodPost, "/activate", `{"user_id":"eve","params_b64":"!!!","public_key_b64":"YWJj","relin_key_b64":"YWJj","initial_balance_ct_b64":"` + validCT + `"}`},
		{"activate_corrupt_ct", http.MethodPost, "/activate", `{"user_id":"eve","params_b64":"YWJj","public_key_b64":"YWJj","relin_key_b64":"YWJj","initial_balance_ct_b64":"` + corruptB64 + `"}`},
		{"activate_whitespace_user", http.MethodPost, "/activate", `{"user_id":" eve ","params_b64":"YWJj","public_key_b64":"YWJj","relin_key_b64":"YWJj","initial_balance_ct_b64":"` + validCT + `"}`},
		{"activate_url_unsafe_query_user", http.MethodPost, "/activate", `{"user_id":"eve?a=1","params_b64":"YWJj","public_key_b64":"YWJj","relin_key_b64":"YWJj","initial_balance_ct_b64":"` + validCT + `"}`},
		{"activate_url_unsafe_hash_user", http.MethodPost, "/activate", `{"user_id":"eve#1","params_b64":"YWJj","public_key_b64":"YWJj","relin_key_b64":"YWJj","initial_balance_ct_b64":"` + validCT + `"}`},
		{"activate_url_unsafe_backslash_user", http.MethodPost, "/activate", `{"user_id":"eve\\1","params_b64":"YWJj","public_key_b64":"YWJj","relin_key_b64":"YWJj","initial_balance_ct_b64":"` + validCT + `"}`},
		{"topup_bad_json", http.MethodPost, "/topup", `{`},
		{"topup_wrong_type", http.MethodPost, "/topup", `{"user_id":"alice","amount_ct_b64":12345}`},
		{"topup_unknown_plaintext_field", http.MethodPost, "/topup", `{"user_id":"alice","amount_ct_b64":"` + validCT + `","amount":5000}`},
		{"topup_trailing_json", http.MethodPost, "/topup", `{"user_id":"alice","amount_ct_b64":"` + validCT + `"}{}`},
		{"topup_bad_base64", http.MethodPost, "/topup", `{"user_id":"alice","amount_ct_b64":"***invalid***"}`},
		{"topup_base64_newline", http.MethodPost, "/topup", `{"user_id":"alice","amount_ct_b64":"YWJj\nZGVm"}`},
		{"topup_corrupt_ct", http.MethodPost, "/topup", `{"user_id":"alice","amount_ct_b64":"` + corruptB64 + `"}`},
		{"transact_missing_product", http.MethodPost, "/transact", `{"user_id":"alice","product_id":"","discount_code":"NONE","quantity_ct_b64":"` + validCT + `","metadata_ct_b64":"` + validCT + `"}`},
		{"transact_corrupt_qty", http.MethodPost, "/transact", `{"user_id":"alice","product_id":"PRD-001","discount_code":"NONE","quantity_ct_b64":"` + corruptB64 + `","metadata_ct_b64":"` + validCT + `"}`},
		{"transact_corrupt_metadata", http.MethodPost, "/transact", `{"user_id":"alice","product_id":"PRD-001","discount_code":"NONE","quantity_ct_b64":"` + validCT + `","metadata_ct_b64":"` + corruptB64 + `"}`},
		{"batch_empty_items", http.MethodPost, "/batch-quote", `{"user_id":"alice","items":[],"quantities_ct_b64":"` + validCT + `"}`},
		{"batch_corrupt_ct", http.MethodPost, "/batch-quote", `{"user_id":"alice","items":[{"product_id":"PRD-001","discount_code":"NONE"}],"quantities_ct_b64":"` + corruptB64 + `"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.doRaw(t, tc.method, tc.path, []byte(tc.body))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s: status = %d, want 400 (body=%s)", tc.name, rec.Code, rec.Body.String())
			}
		})
	}

	balRec := env.doJSON(t, http.MethodGet, "/balance/alice", nil)
	var bal balanceResponse
	_ = json.Unmarshal(balRec.Body.Bytes(), &bal)
	if bal.BalanceCTB64 != initial.BalanceCTB64 {
		t.Fatal("alice balance ciphertext changed after rejected requests")
	}

	histRec := env.doJSON(t, http.MethodGet, "/transactions/alice", nil)
	var hist transactionsResponse
	_ = json.Unmarshal(histRec.Body.Bytes(), &hist)
	if len(hist.Transactions) != 0 {
		t.Fatalf("alice transactions mutated after rejected requests: %d", len(hist.Transactions))
	}
}

type failingEvaluator struct {
	base crypto.ServerEvaluator
}

func (f failingEvaluator) ValidateArtifacts(pub crypto.PublicArtifacts) error {
	return f.base.ValidateArtifacts(pub)
}

func (f failingEvaluator) ValidateCiphertext(paramsB64, ctB64 string) error {
	return f.base.ValidateCiphertext(paramsB64, ctB64)
}

func (f failingEvaluator) EvalTopup(pub crypto.PublicArtifacts, balanceCTB64, topupCTB64 string) (crypto.TopupEvalResult, error) {
	return crypto.TopupEvalResult{}, errors.New("simulated eval topup failure")
}

func (f failingEvaluator) EvalTransact(pub crypto.PublicArtifacts, balanceCTB64, qtyCTB64 string, price, discountRate, fixedCut float64) (crypto.TransactEvalResult, error) {
	return crypto.TransactEvalResult{}, errors.New("simulated eval transact failure")
}

func (f failingEvaluator) EvalBatchSIMD(pub crypto.PublicArtifacts, qtyVecCTB64 string, items []crypto.BatchItem) (crypto.BatchEvalResult, error) {
	return crypto.BatchEvalResult{}, errors.New("simulated eval batch failure")
}

func TestEvalFailureLeavesStateUnchanged(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "fail_eval.db")
	env := newTestEnvWithDB(t, dbPath, failingEvaluator{base: crypto.NewServerEvaluator()})

	keys := env.activateUser(t, "alice", "profile_a")
	ct, _ := env.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 100)
	metaCT, _ := env.client.EncryptVector(keys.ParamsB64, keys.PublicB64, []float64{1, 1, 0})

	topRec := env.doJSON(t, http.MethodPost, "/topup", topupRequest{
		UserID:      "alice",
		AmountCTB64: ct,
	})
	if topRec.Code != http.StatusBadRequest {
		t.Fatalf("topup eval error status = %d, want 400", topRec.Code)
	}

	txRec := env.doJSON(t, http.MethodPost, "/transact", transactRequest{
		UserID:        "alice",
		ProductID:     "PRD-001",
		DiscountCode:  "NONE",
		QuantityCTB64: ct,
		MetadataCTB64: metaCT,
	})
	if txRec.Code != http.StatusBadRequest {
		t.Fatalf("transact eval error status = %d, want 400", txRec.Code)
	}

	batchRec := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           []batchQuoteItemRequest{{ProductID: "PRD-001", DiscountCode: "NONE"}},
		QuantitiesCTB64: ct,
	})
	if batchRec.Code != http.StatusBadRequest {
		t.Fatalf("batch eval error status = %d, want 400", batchRec.Code)
	}

	histRec := env.doJSON(t, http.MethodGet, "/transactions/alice", nil)
	var hist transactionsResponse
	_ = json.Unmarshal(histRec.Body.Bytes(), &hist)
	if len(hist.Transactions) != 0 {
		t.Fatalf("expected 0 transactions after eval failure, got %d", len(hist.Transactions))
	}
}

func TestU10UnactivatedAccountAndUnknownCatalog(t *testing.T) {
	env := newTestEnv(t)
	keys := testKeysForProfile(t, env.client, "profile_a")
	ct, _ := env.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 100)
	metaCT, _ := env.client.EncryptVector(keys.ParamsB64, keys.PublicB64, []float64{1, 1, 0})

	if rec := env.doJSON(t, http.MethodGet, "/balance/ghost", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("ghost balance status = %d, want 404", rec.Code)
	}
	if rec := env.doJSON(t, http.MethodGet, "/transactions/ghost", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("ghost transactions status = %d, want 404", rec.Code)
	}
	if rec := env.doJSON(t, http.MethodPost, "/topup", topupRequest{UserID: "ghost", AmountCTB64: ct}); rec.Code != http.StatusNotFound {
		t.Fatalf("ghost topup status = %d, want 404", rec.Code)
	}
	if rec := env.doJSON(t, http.MethodPost, "/transact", transactRequest{
		UserID:        "ghost",
		ProductID:     "PRD-001",
		DiscountCode:  "NONE",
		QuantityCTB64: ct,
		MetadataCTB64: metaCT,
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("ghost transact status = %d, want 404", rec.Code)
	}
	if rec := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "ghost",
		Items:           []batchQuoteItemRequest{{ProductID: "PRD-001", DiscountCode: "NONE"}},
		QuantitiesCTB64: ct,
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("ghost batch-quote status = %d, want 404", rec.Code)
	}

	aliceKeys := env.activateUser(t, "alice", "profile_a")
	aliceCT, _ := env.client.EncryptScalar(aliceKeys.ParamsB64, aliceKeys.PublicB64, 1)

	if rec := env.doJSON(t, http.MethodPost, "/transact", transactRequest{
		UserID:        "alice",
		ProductID:     "PRD-999",
		DiscountCode:  "NONE",
		QuantityCTB64: aliceCT,
		MetadataCTB64: metaCT,
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown product status = %d, want 404", rec.Code)
	}
	if rec := env.doJSON(t, http.MethodPost, "/transact", transactRequest{
		UserID:        "alice",
		ProductID:     "PRD-001",
		DiscountCode:  "UNKNOWN",
		QuantityCTB64: aliceCT,
		MetadataCTB64: metaCT,
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown discount status = %d, want 404", rec.Code)
	}
}

func TestBatchQuoteSIMD(t *testing.T) {
	env := newTestEnv(t)
	keys := env.activateUser(t, "alice", "profile_a")
	initial := env.topupUser(t, "alice", keys, 100000)

	items2 := []batchQuoteItemRequest{
		{ProductID: "PRD-001", DiscountCode: "COMBO10"},
		{ProductID: "PRD-002", DiscountCode: "NONE"},
	}
	qty2CT, _ := env.client.EncryptVector(keys.ParamsB64, keys.PublicB64, []float64{2, 3})
	rec2 := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           items2,
		QuantitiesCTB64: qty2CT,
	})
	if rec2.Code != http.StatusOK {
		t.Fatalf("batch 2 status = %d, want 200 (body=%s)", rec2.Code, rec2.Body.String())
	}
	if rec2.Header().Get("X-Eval-Time-Ns") == "" {
		t.Fatal("expected X-Eval-Time-Ns header on batch-quote response")
	}
	var resp2 batchQuoteResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)
	if resp2.Count != 2 {
		t.Fatalf("batch 2 count = %d, want 2", resp2.Count)
	}
	bills2, _ := env.client.DecryptVector(keys.ParamsB64, keys.SecretB64, resp2.BillsCTB64, 2)
	assertNear(t, "slot 0", bills2[0], 22000, 1e-2)
	assertNear(t, "slot 1", bills2[1], 75000, 1e-2)

	items8 := []batchQuoteItemRequest{
		{ProductID: "PRD-001", DiscountCode: "NONE"},
		{ProductID: "PRD-001", DiscountCode: "DISC10"},
		{ProductID: "PRD-001", DiscountCode: "CUT500"},
		{ProductID: "PRD-001", DiscountCode: "COMBO10"},
		{ProductID: "PRD-002", DiscountCode: "NONE"},
		{ProductID: "PRD-002", DiscountCode: "DISC10"},
		{ProductID: "PRD-003", DiscountCode: "CUT500"},
		{ProductID: "PRD-004", DiscountCode: "COMBO10"},
	}
	qtys8 := []float64{1, 2, 3, 2, 1, 2, 2, 1}
	want8 := []float64{12500, 22500, 37000, 22000, 25000, 45000, 35500, 40000}
	qty8CT, _ := env.client.EncryptVector(keys.ParamsB64, keys.PublicB64, qtys8)
	rec8 := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           items8,
		QuantitiesCTB64: qty8CT,
	})
	if rec8.Code != http.StatusOK {
		t.Fatalf("batch 8 status = %d, want 200", rec8.Code)
	}
	var resp8 batchQuoteResponse
	_ = json.Unmarshal(rec8.Body.Bytes(), &resp8)
	if resp8.Count != 8 {
		t.Fatalf("batch 8 count = %d, want 8", resp8.Count)
	}
	bills8, _ := env.client.DecryptVector(keys.ParamsB64, keys.SecretB64, resp8.BillsCTB64, 8)
	for i, w := range want8 {
		assertNear(t, "batch8 slot", bills8[i], w, 1e-2)
	}

	balRec := env.doJSON(t, http.MethodGet, "/balance/alice", nil)
	var bal balanceResponse
	_ = json.Unmarshal(balRec.Body.Bytes(), &bal)
	if bal.BalanceCTB64 != initial.BalanceCTB64 {
		t.Fatal("batch-quote modified account balance")
	}

	histRec := env.doJSON(t, http.MethodGet, "/transactions/alice", nil)
	var hist transactionsResponse
	_ = json.Unmarshal(histRec.Body.Bytes(), &hist)
	if len(hist.Transactions) != 0 {
		t.Fatal("batch-quote added transaction history")
	}

	badProdRec := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           []batchQuoteItemRequest{{ProductID: "PRD-404", DiscountCode: "NONE"}},
		QuantitiesCTB64: qty2CT,
	})
	if badProdRec.Code != http.StatusNotFound {
		t.Fatalf("batch unknown product status = %d, want 404", badProdRec.Code)
	}
}

func TestAtomicRollbackOnCommitFailure(t *testing.T) {
	env := newTestEnv(t)
	keys := env.activateUser(t, "alice", "profile_a")
	ctx := context.Background()

	bal1, _ := env.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 500)
	bill1, _ := env.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 100)
	meta1, _ := env.client.EncryptVector(keys.ParamsB64, keys.PublicB64, []float64{1, 1, 0})

	err := env.store.CommitTransaction(ctx, "alice", bal1, TransactionRecord{
		TransactionID: "tx-fixed-id",
		MetadataCTB64: meta1,
		BillCTB64:     bill1,
	})
	if err != nil {
		t.Fatalf("first commit failed: %v", err)
	}

	bal2, _ := env.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 250)
	err = env.store.CommitTransaction(ctx, "alice", bal2, TransactionRecord{
		TransactionID: "tx-fixed-id",
		MetadataCTB64: meta1,
		BillCTB64:     bill1,
	})
	if err == nil {
		t.Fatal("expected duplicate transaction_id commit to fail")
	}

	acc, err := env.store.GetAccount(ctx, "alice")
	if err != nil {
		t.Fatalf("get account: %v", err)
	}
	if acc.BalanceCTB64 != bal1 {
		t.Fatal("balance was not rolled back when transaction insert failed")
	}
	recs, err := env.store.ListTransactions(ctx, "alice", 0, 0)
	if err != nil {
		t.Fatalf("list transactions: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("transaction count = %d, want 1", len(recs))
	}
}

func TestConcurrentTopupAndTransactNoLostUpdates(t *testing.T) {
	env := newTestEnv(t)
	aliceKeys := env.activateUser(t, "alice", "profile_a")
	bobKeys := env.activateUser(t, "bob", "profile_b")

	const workers = 4
	var wg sync.WaitGroup
	wg.Add(workers * 3)

	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			env.topupUser(t, "alice", aliceKeys, 10000)
		}()
		go func() {
			defer wg.Done()
			env.transactUser(t, "alice", aliceKeys, "PRD-001", "NONE", 1)
		}()
		go func() {
			defer wg.Done()
			env.topupUser(t, "bob", bobKeys, 500)
		}()
	}
	wg.Wait()

	aliceRec := env.doJSON(t, http.MethodGet, "/balance/alice", nil)
	var aliceBal balanceResponse
	_ = json.Unmarshal(aliceRec.Body.Bytes(), &aliceBal)
	gotAlice, _ := env.client.DecryptScalar(aliceKeys.ParamsB64, aliceKeys.SecretB64, aliceBal.BalanceCTB64)
	assertNear(t, "concurrent alice balance", gotAlice, float64(workers)*(10000-12500), 1e-2)

	bobRec := env.doJSON(t, http.MethodGet, "/balance/bob", nil)
	var bobBal balanceResponse
	_ = json.Unmarshal(bobRec.Body.Bytes(), &bobBal)
	gotBob, _ := env.client.DecryptScalar(bobKeys.ParamsB64, bobKeys.SecretB64, bobBal.BalanceCTB64)
	assertNear(t, "concurrent bob balance", gotBob, float64(workers)*500, 1e-2)

	histRec := env.doJSON(t, http.MethodGet, "/transactions/alice", nil)
	var hist transactionsResponse
	_ = json.Unmarshal(histRec.Body.Bytes(), &hist)
	if len(hist.Transactions) != workers {
		t.Fatalf("alice transaction count = %d, want %d", len(hist.Transactions), workers)
	}
}

func TestSQLiteSchemaPrivacyInvariant(t *testing.T) {
	env := newTestEnv(t)

	checkCols := func(table string, forbidden map[string]bool) {
		rows, err := env.store.db.Query("PRAGMA table_info(" + table + ")")
		if err != nil {
			t.Fatalf("pragma table_info(%s): %v", table, err)
		}
		defer rows.Close()
		for rows.Next() {
			var (
				cid     int
				name    string
				colType string
				notNull int
				dflt    any
				pk      int
			)
			if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
				t.Fatalf("scan pragma: %v", err)
			}
			if forbidden[name] {
				t.Fatalf("table %s contains forbidden column %q", table, name)
			}
		}
	}

	checkCols("accounts", map[string]bool{
		"secret_key":     true,
		"secret_key_b64": true,
		"balance":        true,
	})
	checkCols("transactions", map[string]bool{
		"secret_key":     true,
		"secret_key_b64": true,
		"product_id":     true,
		"discount_code":  true,
		"quantity":       true,
		"price":          true,
		"bill":           true,
	})
}

func TestCatalogEmptyAndNoneDiscountLookup(t *testing.T) {
	env := newTestEnv(t)

	for _, code := range []string{"", "   ", "NONE"} {
		d, ok := env.catalog.FindDiscount(code)
		if !ok {
			t.Fatalf("FindDiscount(%q) = not found, want found", code)
		}
		if d.Code != "NONE" || d.Rate != 0 || d.FixedCut != 0 {
			t.Fatalf("FindDiscount(%q) = %+v, want NONE (0, 0)", code, d)
		}
	}

	minimalPath := filepath.Join(t.TempDir(), "minimal_catalog.json")
	minimalJSON := `{"products":[{"id":"P1","num_id":1,"name":"Cake","price":10000}],"discounts":[]}`
	if err := os.WriteFile(minimalPath, []byte(minimalJSON), 0o600); err != nil {
		t.Fatalf("write minimal catalog: %v", err)
	}
	minimalCat, err := LoadCatalog(minimalPath)
	if err != nil {
		t.Fatalf("load minimal catalog: %v", err)
	}
	for _, code := range []string{"", "NONE"} {
		d, ok := minimalCat.FindDiscount(code)
		if !ok || d.Rate != 0 || d.FixedCut != 0 {
			t.Fatalf("minimal FindDiscount(%q) = (%+v, %v), want (0, 0, true)", code, d, ok)
		}
	}

	keys := env.activateUser(t, "alice", "profile_a")
	env.topupUser(t, "alice", keys, 100000)

	resp := env.transactUser(t, "alice", keys, "PRD-001", "", 2)
	bill, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, resp.BillCTB64)
	bal, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, resp.BalanceCTB64)
	assertNear(t, "empty discount bill", bill, 25000, 1e-2)
	assertNear(t, "empty discount balance", bal, 75000, 1e-2)

	qtyCT, _ := env.client.EncryptVector(keys.ParamsB64, keys.PublicB64, []float64{2})
	batchRec := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           []batchQuoteItemRequest{{ProductID: "PRD-001", DiscountCode: ""}},
		QuantitiesCTB64: qtyCT,
	})
	if batchRec.Code != http.StatusOK {
		t.Fatalf("batch empty discount status = %d, want 200", batchRec.Code)
	}
	var batchResp batchQuoteResponse
	_ = json.Unmarshal(batchRec.Body.Bytes(), &batchResp)
	bills, _ := env.client.DecryptVector(keys.ParamsB64, keys.SecretB64, batchResp.BillsCTB64, 1)
	assertNear(t, "batch empty discount bill", bills[0], 25000, 1e-2)
}

func TestSQLitePragmasAndAutoCreateStoreDB(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "store.db")
	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer store.Close()

	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected store.db to be created automatically: %v", err)
	}

	var journalMode string
	if err := store.db.QueryRow("PRAGMA journal_mode;").Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	var foreignKeys int
	if err := store.db.QueryRow("PRAGMA foreign_keys;").Scan(&foreignKeys); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}

	_, err = store.db.Exec(
		`INSERT INTO transactions (transaction_id, user_id, metadata_ct_b64, bill_ct_b64, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		"tx-orphan",
		"nonexistent-user",
		"YWJj",
		"YWJj",
		nowUTC(),
	)
	if err == nil {
		t.Fatal("expected foreign key constraint error for orphan transaction")
	}
}

type spyEvaluator struct {
	base                crypto.ServerEvaluator
	validateArtifactCnt int
	validateCTCnt       int
	evalTopupCnt        int
	evalTransactCnt     int
	lastPrice           float64
	lastDiscountRate    float64
	lastFixedCut        float64
}

func (s *spyEvaluator) ValidateArtifacts(pub crypto.PublicArtifacts) error {
	s.validateArtifactCnt++
	return s.base.ValidateArtifacts(pub)
}

func (s *spyEvaluator) ValidateCiphertext(paramsB64, ctB64 string) error {
	s.validateCTCnt++
	return s.base.ValidateCiphertext(paramsB64, ctB64)
}

func (s *spyEvaluator) EvalTopup(pub crypto.PublicArtifacts, balanceCTB64, topupCTB64 string) (crypto.TopupEvalResult, error) {
	s.evalTopupCnt++
	return s.base.EvalTopup(pub, balanceCTB64, topupCTB64)
}

func (s *spyEvaluator) EvalTransact(pub crypto.PublicArtifacts, balanceCTB64, qtyCTB64 string, price, discountRate, fixedCut float64) (crypto.TransactEvalResult, error) {
	s.evalTransactCnt++
	s.lastPrice = price
	s.lastDiscountRate = discountRate
	s.lastFixedCut = fixedCut
	return s.base.EvalTransact(pub, balanceCTB64, qtyCTB64, price, discountRate, fixedCut)
}

func (s *spyEvaluator) EvalBatchSIMD(pub crypto.PublicArtifacts, qtyVecCTB64 string, items []crypto.BatchItem) (crypto.BatchEvalResult, error) {
	return s.base.EvalBatchSIMD(pub, qtyVecCTB64, items)
}

func TestFullWorkflowActivateCheckTopupTransactGetTransact(t *testing.T) {
	spy := &spyEvaluator{base: crypto.NewServerEvaluator()}
	dbPath := filepath.Join(t.TempDir(), "workflow.db")
	env := newTestEnvWithDB(t, dbPath, spy)

	keys := env.activateUser(t, "alice", "profile_a")
	if spy.validateArtifactCnt != 1 || spy.validateCTCnt != 1 {
		t.Fatalf("activate evaluator calls: artifacts=%d ct=%d, want 1, 1", spy.validateArtifactCnt, spy.validateCTCnt)
	}

	bal0Rec := env.doJSON(t, http.MethodGet, "/balance/alice", nil)
	if bal0Rec.Code != http.StatusOK {
		t.Fatalf("check balance status = %d, want 200", bal0Rec.Code)
	}
	var bal0 balanceResponse
	_ = json.Unmarshal(bal0Rec.Body.Bytes(), &bal0)
	v0, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, bal0.BalanceCTB64)
	assertNear(t, "balance after activate", v0, 0, 1e-2)

	topResp := env.topupUser(t, "alice", keys, 100000)
	v1, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, topResp.BalanceCTB64)
	assertNear(t, "balance after topup", v1, 100000, 1e-2)
	if spy.evalTopupCnt != 1 || spy.validateCTCnt != 2 {
		t.Fatalf("topup evaluator calls: evalTopup=%d ct=%d, want 1, 2", spy.evalTopupCnt, spy.validateCTCnt)
	}

	txResp := env.transactUser(t, "alice", keys, "PRD-001", "COMBO10", 2)
	bill, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, txResp.BillCTB64)
	balAfter, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, txResp.BalanceCTB64)
	assertNear(t, "transact bill", bill, 22000, 1e-2)
	assertNear(t, "transact balance", balAfter, 78000, 1e-2)
	if spy.evalTransactCnt != 1 || spy.validateCTCnt != 4 {
		t.Fatalf("transact evaluator calls: evalTransact=%d ct=%d, want 1, 4", spy.evalTransactCnt, spy.validateCTCnt)
	}
	assertNear(t, "passed price", spy.lastPrice, 12500, 1e-9)
	assertNear(t, "passed discount rate", spy.lastDiscountRate, 0.1, 1e-9)
	assertNear(t, "passed fixed cut", spy.lastFixedCut, 500, 1e-9)

	balFinalRec := env.doJSON(t, http.MethodGet, "/balance/alice", nil)
	var balFinal balanceResponse
	_ = json.Unmarshal(balFinalRec.Body.Bytes(), &balFinal)
	vFinal, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, balFinal.BalanceCTB64)
	assertNear(t, "final check balance", vFinal, 78000, 1e-2)

	histRec := env.doJSON(t, http.MethodGet, "/transactions/alice", nil)
	if histRec.Code != http.StatusOK {
		t.Fatalf("get transactions status = %d, want 200", histRec.Code)
	}
	var hist transactionsResponse
	_ = json.Unmarshal(histRec.Body.Bytes(), &hist)
	if len(hist.Transactions) != 1 || hist.Transactions[0].TransactionID != txResp.TransactionID {
		t.Fatalf("unexpected history: %+v", hist.Transactions)
	}
	histBill, _ := env.client.DecryptScalar(keys.ParamsB64, keys.SecretB64, hist.Transactions[0].BillCTB64)
	histMeta, _ := env.client.DecryptVector(keys.ParamsB64, keys.SecretB64, hist.Transactions[0].MetadataCTB64, 3)
	assertNear(t, "history bill", histBill, 22000, 1e-2)
	assertNear(t, "history meta product", histMeta[0], 1, 1e-2)
	assertNear(t, "history meta qty", histMeta[1], 2, 1e-2)
	assertNear(t, "history meta discount", histMeta[2], 3, 1e-2)
}

type emptyResultEvaluator struct {
	base crypto.ServerEvaluator
}

func (e emptyResultEvaluator) ValidateArtifacts(pub crypto.PublicArtifacts) error {
	return e.base.ValidateArtifacts(pub)
}

func (e emptyResultEvaluator) ValidateCiphertext(paramsB64, ctB64 string) error {
	return e.base.ValidateCiphertext(paramsB64, ctB64)
}

func (e emptyResultEvaluator) EvalTopup(pub crypto.PublicArtifacts, balanceCTB64, topupCTB64 string) (crypto.TopupEvalResult, error) {
	return crypto.TopupEvalResult{}, nil
}

func (e emptyResultEvaluator) EvalTransact(pub crypto.PublicArtifacts, balanceCTB64, qtyCTB64 string, price, discountRate, fixedCut float64) (crypto.TransactEvalResult, error) {
	return crypto.TransactEvalResult{}, nil
}

func (e emptyResultEvaluator) EvalBatchSIMD(pub crypto.PublicArtifacts, qtyVecCTB64 string, items []crypto.BatchItem) (crypto.BatchEvalResult, error) {
	return crypto.BatchEvalResult{}, nil
}

func TestEmptyEvaluatorOutputRejectedWithoutMutation(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "empty_eval.db")
	env := newTestEnvWithDB(t, dbPath, emptyResultEvaluator{base: crypto.NewServerEvaluator()})
	keys := env.activateUser(t, "alice", "profile_a")
	beforeBal, _ := env.store.GetBalance(context.Background(), "alice")

	ct, _ := env.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 10)
	metaCT, _ := env.client.EncryptVector(keys.ParamsB64, keys.PublicB64, []float64{1, 1, 0})

	if rec := env.doJSON(t, http.MethodPost, "/topup", topupRequest{UserID: "alice", AmountCTB64: ct}); rec.Code != http.StatusInternalServerError {
		t.Fatalf("empty topup output status = %d, want 500", rec.Code)
	}
	if rec := env.doJSON(t, http.MethodPost, "/transact", transactRequest{
		UserID:        "alice",
		ProductID:     "PRD-001",
		DiscountCode:  "NONE",
		QuantityCTB64: ct,
		MetadataCTB64: metaCT,
	}); rec.Code != http.StatusInternalServerError {
		t.Fatalf("empty transact output status = %d, want 500", rec.Code)
	}
	if rec := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           []batchQuoteItemRequest{{ProductID: "PRD-001", DiscountCode: "NONE"}},
		QuantitiesCTB64: ct,
	}); rec.Code != http.StatusInternalServerError {
		t.Fatalf("empty batch output status = %d, want 500", rec.Code)
	}

	afterBal, _ := env.store.GetBalance(context.Background(), "alice")
	if afterBal != beforeBal {
		t.Fatal("balance mutated despite empty evaluator output")
	}
}

func TestU08MissingRequiredFieldsAndEmptyBodies(t *testing.T) {
	env := newTestEnv(t)
	keys := env.activateUser(t, "alice", "profile_a")
	initial := env.topupUser(t, "alice", keys, 25000)
	validCT, _ := env.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 1)

	cases := []struct {
		name string
		path string
		body string
	}{
		{"activate_empty_body", "/activate", ``},
		{"activate_null_body", "/activate", `null`},
		{"activate_array_body", "/activate", `[]`},
		{"activate_missing_user", "/activate", `{"params_b64":"YWJj","public_key_b64":"YWJj","relin_key_b64":"YWJj","initial_balance_ct_b64":"` + validCT + `"}`},
		{"activate_missing_params", "/activate", `{"user_id":"eve","public_key_b64":"YWJj","relin_key_b64":"YWJj","initial_balance_ct_b64":"` + validCT + `"}`},
		{"activate_missing_pk", "/activate", `{"user_id":"eve","params_b64":"YWJj","relin_key_b64":"YWJj","initial_balance_ct_b64":"` + validCT + `"}`},
		{"activate_missing_rk", "/activate", `{"user_id":"eve","params_b64":"YWJj","public_key_b64":"YWJj","initial_balance_ct_b64":"` + validCT + `"}`},
		{"activate_missing_balance", "/activate", `{"user_id":"eve","params_b64":"YWJj","public_key_b64":"YWJj","relin_key_b64":"YWJj"}`},
		{"topup_empty_body", "/topup", ``},
		{"topup_missing_user", "/topup", `{"amount_ct_b64":"` + validCT + `"}`},
		{"topup_missing_amount", "/topup", `{"user_id":"alice"}`},
		{"transact_missing_user", "/transact", `{"product_id":"PRD-001","discount_code":"NONE","quantity_ct_b64":"` + validCT + `","metadata_ct_b64":"` + validCT + `"}`},
		{"transact_whitespace_product", "/transact", `{"user_id":"alice","product_id":"   ","discount_code":"NONE","quantity_ct_b64":"` + validCT + `","metadata_ct_b64":"` + validCT + `"}`},
		{"transact_missing_qty", "/transact", `{"user_id":"alice","product_id":"PRD-001","discount_code":"NONE","metadata_ct_b64":"` + validCT + `"}`},
		{"transact_missing_meta", "/transact", `{"user_id":"alice","product_id":"PRD-001","discount_code":"NONE","quantity_ct_b64":"` + validCT + `"}`},
		{"batch_missing_user", "/batch-quote", `{"items":[{"product_id":"PRD-001","discount_code":"NONE"}],"quantities_ct_b64":"` + validCT + `"}`},
		{"batch_missing_item_product", "/batch-quote", `{"user_id":"alice","items":[{"product_id":"  ","discount_code":"NONE"}],"quantities_ct_b64":"` + validCT + `"}`},
		{"batch_missing_qty", "/batch-quote", `{"user_id":"alice","items":[{"product_id":"PRD-001","discount_code":"NONE"}]}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.doRaw(t, http.MethodPost, tc.path, []byte(tc.body))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s: status = %d, want 400 (body=%s)", tc.name, rec.Code, rec.Body.String())
			}
		})
	}

	afterBal, _ := env.store.GetBalance(context.Background(), "alice")
	if afterBal != initial.BalanceCTB64 {
		t.Fatal("alice balance mutated after rejected missing-field requests")
	}
}

type rejectValidationEvaluator struct {
	base           crypto.ServerEvaluator
	rejectArtifact bool
	rejectCT       bool
}

func (r *rejectValidationEvaluator) ValidateArtifacts(pub crypto.PublicArtifacts) error {
	if r.rejectArtifact {
		return errors.New("artifact validation failed")
	}
	return r.base.ValidateArtifacts(pub)
}

func (r *rejectValidationEvaluator) ValidateCiphertext(paramsB64, ctB64 string) error {
	if r.rejectCT {
		return errors.New("ciphertext validation failed")
	}
	return r.base.ValidateCiphertext(paramsB64, ctB64)
}

func (r *rejectValidationEvaluator) EvalTopup(pub crypto.PublicArtifacts, balanceCTB64, topupCTB64 string) (crypto.TopupEvalResult, error) {
	return r.base.EvalTopup(pub, balanceCTB64, topupCTB64)
}

func (r *rejectValidationEvaluator) EvalTransact(pub crypto.PublicArtifacts, balanceCTB64, qtyCTB64 string, price, discountRate, fixedCut float64) (crypto.TransactEvalResult, error) {
	return r.base.EvalTransact(pub, balanceCTB64, qtyCTB64, price, discountRate, fixedCut)
}

func (r *rejectValidationEvaluator) EvalBatchSIMD(pub crypto.PublicArtifacts, qtyVecCTB64 string, items []crypto.BatchItem) (crypto.BatchEvalResult, error) {
	return r.base.EvalBatchSIMD(pub, qtyVecCTB64, items)
}

func TestU08ValidateArtifactsAndCiphertextErrors(t *testing.T) {
	eval := &rejectValidationEvaluator{base: crypto.NewServerEvaluator()}
	dbPath := filepath.Join(t.TempDir(), "val_reject.db")
	env := newTestEnvWithDB(t, dbPath, eval)

	keys := env.activateUser(t, "alice", "profile_a")
	beforeBal, _ := env.store.GetBalance(context.Background(), "alice")
	validCT, _ := env.client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 5)
	metaCT, _ := env.client.EncryptVector(keys.ParamsB64, keys.PublicB64, []float64{1, 5, 0})

	eval.rejectArtifact = true
	rec := env.doJSON(t, http.MethodPost, "/activate", activateRequest{
		UserID:              "bob",
		ParamsB64:           keys.ParamsB64,
		PublicKeyB64:        keys.PublicB64,
		RelinKeyB64:         keys.RelinB64,
		InitialBalanceCTB64: validCT,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reject artifacts status = %d, want 400", rec.Code)
	}
	if exists, _ := env.store.AccountExists(context.Background(), "bob"); exists {
		t.Fatal("bob account created despite ValidateArtifacts failure")
	}

	eval.rejectArtifact = false
	eval.rejectCT = true
	if r := env.doJSON(t, http.MethodPost, "/activate", activateRequest{
		UserID:              "bob",
		ParamsB64:           keys.ParamsB64,
		PublicKeyB64:        keys.PublicB64,
		RelinKeyB64:         keys.RelinB64,
		InitialBalanceCTB64: validCT,
	}); r.Code != http.StatusBadRequest {
		t.Fatalf("activate reject ct status = %d, want 400", r.Code)
	}
	if r := env.doJSON(t, http.MethodPost, "/topup", topupRequest{
		UserID:      "alice",
		AmountCTB64: validCT,
	}); r.Code != http.StatusBadRequest {
		t.Fatalf("topup reject ct status = %d, want 400", r.Code)
	}
	if r := env.doJSON(t, http.MethodPost, "/transact", transactRequest{
		UserID:        "alice",
		ProductID:     "PRD-001",
		DiscountCode:  "NONE",
		QuantityCTB64: validCT,
		MetadataCTB64: metaCT,
	}); r.Code != http.StatusBadRequest {
		t.Fatalf("transact reject ct status = %d, want 400", r.Code)
	}
	if r := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           []batchQuoteItemRequest{{ProductID: "PRD-001", DiscountCode: "NONE"}},
		QuantitiesCTB64: validCT,
	}); r.Code != http.StatusBadRequest {
		t.Fatalf("batch reject ct status = %d, want 400", r.Code)
	}

	afterBal, _ := env.store.GetBalance(context.Background(), "alice")
	if afterBal != beforeBal {
		t.Fatal("alice balance mutated despite ValidateCiphertext failure")
	}
}

func TestHTTPServerHardeningLimitsAndTimeouts(t *testing.T) {
	if defaultMaxBodyBytes != 128<<20 {
		t.Fatalf("defaultMaxBodyBytes = %d, want %d", defaultMaxBodyBytes, 128<<20)
	}

	env := newTestEnv(t)
	httpSrv := newHTTPServer(":0", env.handler)
	if httpSrv.ReadHeaderTimeout != 10*time.Second {
		t.Fatalf("ReadHeaderTimeout = %v, want 10s", httpSrv.ReadHeaderTimeout)
	}
	if httpSrv.ReadTimeout != 60*time.Second {
		t.Fatalf("ReadTimeout = %v, want 60s", httpSrv.ReadTimeout)
	}
	if httpSrv.WriteTimeout != 120*time.Second {
		t.Fatalf("WriteTimeout = %v, want 120s", httpSrv.WriteTimeout)
	}
	if httpSrv.IdleTimeout != 120*time.Second {
		t.Fatalf("IdleTimeout = %v, want 120s", httpSrv.IdleTimeout)
	}

	env.server.maxBodyBytes = 128
	ts := httptest.NewServer(env.server.routes())
	defer ts.Close()

	oversized := strings.Repeat("A", 512)
	body := `{"user_id":"alice","amount_ct_b64":"` + oversized + `"}`
	resp, err := http.Post(ts.URL+"/topup", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("post oversized request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want 413", resp.StatusCode)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", resp.Header.Get("X-Content-Type-Options"))
	}
}

type opaqueEvaluator struct{}

func (opaqueEvaluator) ValidateArtifacts(pub crypto.PublicArtifacts) error {
	return nil
}

func (opaqueEvaluator) ValidateCiphertext(paramsB64, ctB64 string) error {
	return nil
}

func (opaqueEvaluator) EvalTopup(pub crypto.PublicArtifacts, balanceCTB64, topupCTB64 string) (crypto.TopupEvalResult, error) {
	return crypto.TopupEvalResult{
		BalanceCTB64: base64.StdEncoding.EncodeToString([]byte("opaque-ct-bal-after-topup")),
		EvalTimeNs:   42,
	}, nil
}

func (opaqueEvaluator) EvalTransact(pub crypto.PublicArtifacts, balanceCTB64, qtyCTB64 string, price, discountRate, fixedCut float64) (crypto.TransactEvalResult, error) {
	return crypto.TransactEvalResult{
		BillCTB64:    base64.StdEncoding.EncodeToString([]byte("opaque-ct-bill")),
		BalanceCTB64: base64.StdEncoding.EncodeToString([]byte("opaque-ct-bal-after-tx")),
		EvalTimeNs:   84,
	}, nil
}

func (opaqueEvaluator) EvalBatchSIMD(pub crypto.PublicArtifacts, qtyVecCTB64 string, items []crypto.BatchItem) (crypto.BatchEvalResult, error) {
	return crypto.BatchEvalResult{
		BillsCTB64: base64.StdEncoding.EncodeToString([]byte("opaque-ct-batch")),
		Count:      len(items),
		EvalTimeNs: 99,
	}, nil
}

func TestZeroPlaintextLeakAudit(t *testing.T) {
	var logBuf bytes.Buffer
	prevOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() {
		log.SetOutput(prevOut)
	})

	dbPath := filepath.Join(t.TempDir(), "audit.db")
	env := newTestEnvWithDB(t, dbPath, opaqueEvaluator{})

	opaqueZero := base64.StdEncoding.EncodeToString([]byte("opaque-ct-zero"))
	opaqueTopup := base64.StdEncoding.EncodeToString([]byte("opaque-ct-topup"))
	opaqueQty := base64.StdEncoding.EncodeToString([]byte("opaque-ct-qty"))
	opaqueMeta := base64.StdEncoding.EncodeToString([]byte("opaque-ct-meta"))
	opaqueKey := base64.StdEncoding.EncodeToString([]byte("opaque-pub-key"))

	if r := env.doJSON(t, http.MethodPost, "/activate", activateRequest{
		UserID:              "alice",
		ParamsB64:           opaqueKey,
		PublicKeyB64:        opaqueKey,
		RelinKeyB64:         opaqueKey,
		InitialBalanceCTB64: opaqueZero,
	}); r.Code != http.StatusCreated {
		t.Fatalf("activate status = %d, want 201", r.Code)
	}
	if r := env.doJSON(t, http.MethodPost, "/topup", topupRequest{
		UserID:      "alice",
		AmountCTB64: opaqueTopup,
	}); r.Code != http.StatusOK {
		t.Fatalf("topup status = %d, want 200", r.Code)
	}
	if r := env.doJSON(t, http.MethodPost, "/transact", transactRequest{
		UserID:        "alice",
		ProductID:     "PRD-001",
		DiscountCode:  "COMBO10",
		QuantityCTB64: opaqueQty,
		MetadataCTB64: opaqueMeta,
	}); r.Code != http.StatusOK {
		t.Fatalf("transact status = %d, want 200", r.Code)
	}
	if r := env.doJSON(t, http.MethodGet, "/balance/alice", nil); r.Code != http.StatusOK {
		t.Fatalf("balance status = %d, want 200", r.Code)
	}
	if r := env.doJSON(t, http.MethodGet, "/transactions/alice", nil); r.Code != http.StatusOK {
		t.Fatalf("transactions status = %d, want 200", r.Code)
	}

	if logBuf.Len() != 0 {
		t.Fatalf("unexpected server log output during request handling: %q", logBuf.String())
	}

	var storedRow strings.Builder
	rows, err := env.store.db.Query(`SELECT user_id, params_b64, public_key_b64, relin_key_b64, balance_ct_b64 FROM accounts`)
	if err != nil {
		t.Fatalf("query accounts: %v", err)
	}
	for rows.Next() {
		var c1, c2, c3, c4, c5 string
		if err := rows.Scan(&c1, &c2, &c3, &c4, &c5); err != nil {
			t.Fatalf("scan accounts: %v", err)
		}
		storedRow.WriteString(c1 + "|" + c2 + "|" + c3 + "|" + c4 + "|" + c5 + "\n")
	}
	rows.Close()

	txRows, err := env.store.db.Query(`SELECT transaction_id, user_id, metadata_ct_b64, bill_ct_b64 FROM transactions`)
	if err != nil {
		t.Fatalf("query transactions: %v", err)
	}
	for txRows.Next() {
		var c1, c2, c3, c4 string
		if err := txRows.Scan(&c1, &c2, &c3, &c4); err != nil {
			t.Fatalf("scan transactions: %v", err)
		}
		storedRow.WriteString(c1 + "|" + c2 + "|" + c3 + "|" + c4 + "\n")
	}
	txRows.Close()

	dump := storedRow.String()
	for _, forbidden := range []string{"12500", "500", "COMBO10", "PRD-001", "secret"} {
		if strings.Contains(dump, forbidden) {
			t.Fatalf("found forbidden plaintext token %q in sqlite rows", forbidden)
		}
	}
}

func TestBatchQuoteMatchesIndividualTransactAndZeroPadding(t *testing.T) {
	env := newTestEnv(t)
	batchKeys := env.activateUser(t, "alice", "profile_a")
	singleKeys := env.activateUser(t, "bob", "profile_a")
	initialBatch := env.topupUser(t, "alice", batchKeys, 500000)
	env.topupUser(t, "bob", singleKeys, 500000)

	items2 := []batchQuoteItemRequest{
		{ProductID: "PRD-001", DiscountCode: "COMBO10"},
		{ProductID: "PRD-002", DiscountCode: ""},
	}
	paddedQty2CT, _ := env.client.EncryptVector(batchKeys.ParamsB64, batchKeys.PublicB64, []float64{2, 3, 0, 0, 0, 0, 0, 0})
	rec2 := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           items2,
		QuantitiesCTB64: paddedQty2CT,
	})
	if rec2.Code != http.StatusOK {
		t.Fatalf("padded batch 2 status = %d, want 200", rec2.Code)
	}
	var resp2 batchQuoteResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)
	if resp2.Count != 2 {
		t.Fatalf("padded batch 2 count = %d, want 2", resp2.Count)
	}
	bills2, _ := env.client.DecryptVector(batchKeys.ParamsB64, batchKeys.SecretB64, resp2.BillsCTB64, 2)
	assertNear(t, "padded slot 0", bills2[0], 22000, 1e-2)
	assertNear(t, "padded slot 1", bills2[1], 75000, 1e-2)

	items8 := []batchQuoteItemRequest{
		{ProductID: "PRD-001", DiscountCode: "NONE"},
		{ProductID: "PRD-001", DiscountCode: "DISC10"},
		{ProductID: "PRD-001", DiscountCode: "CUT500"},
		{ProductID: "PRD-001", DiscountCode: "COMBO10"},
		{ProductID: "PRD-002", DiscountCode: ""},
		{ProductID: "PRD-002", DiscountCode: "DISC10"},
		{ProductID: "PRD-003", DiscountCode: "CUT500"},
		{ProductID: "PRD-004", DiscountCode: "COMBO10"},
	}
	qtys8 := []float64{1, 2, 3, 2, 1, 2, 2, 1}
	qty8CT, _ := env.client.EncryptVector(batchKeys.ParamsB64, batchKeys.PublicB64, qtys8)
	rec8 := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           items8,
		QuantitiesCTB64: qty8CT,
	})
	if rec8.Code != http.StatusOK {
		t.Fatalf("batch 8 status = %d, want 200", rec8.Code)
	}
	var resp8 batchQuoteResponse
	_ = json.Unmarshal(rec8.Body.Bytes(), &resp8)
	if resp8.Count != 8 {
		t.Fatalf("batch 8 count = %d, want 8", resp8.Count)
	}
	batchBills, _ := env.client.DecryptVector(batchKeys.ParamsB64, batchKeys.SecretB64, resp8.BillsCTB64, 8)

	for i, it := range items8 {
		singleResp := env.transactUser(t, "bob", singleKeys, it.ProductID, it.DiscountCode, qtys8[i])
		singleBill, _ := env.client.DecryptScalar(singleKeys.ParamsB64, singleKeys.SecretB64, singleResp.BillCTB64)
		assertNear(t, "batch vs single slot", batchBills[i], singleBill, 1e-2)
	}

	afterBal, _ := env.store.GetBalance(context.Background(), "alice")
	if afterBal != initialBatch.BalanceCTB64 {
		t.Fatal("alice balance mutated after batch quotes")
	}
	afterHist, _ := env.store.ListTransactions(context.Background(), "alice", 0, 0)
	if len(afterHist) != 0 {
		t.Fatalf("alice history mutated after batch quotes: %d", len(afterHist))
	}
}

type slotLimitEvaluator struct {
	base     crypto.ServerEvaluator
	maxSlots int
	badCount bool
}

func (s slotLimitEvaluator) ValidateArtifacts(pub crypto.PublicArtifacts) error {
	return s.base.ValidateArtifacts(pub)
}

func (s slotLimitEvaluator) ValidateCiphertext(paramsB64, ctB64 string) error {
	return s.base.ValidateCiphertext(paramsB64, ctB64)
}

func (s slotLimitEvaluator) EvalTopup(pub crypto.PublicArtifacts, balanceCTB64, topupCTB64 string) (crypto.TopupEvalResult, error) {
	return s.base.EvalTopup(pub, balanceCTB64, topupCTB64)
}

func (s slotLimitEvaluator) EvalTransact(pub crypto.PublicArtifacts, balanceCTB64, qtyCTB64 string, price, discountRate, fixedCut float64) (crypto.TransactEvalResult, error) {
	return s.base.EvalTransact(pub, balanceCTB64, qtyCTB64, price, discountRate, fixedCut)
}

func (s slotLimitEvaluator) EvalBatchSIMD(pub crypto.PublicArtifacts, qtyVecCTB64 string, items []crypto.BatchItem) (crypto.BatchEvalResult, error) {
	if len(items) > s.maxSlots {
		return crypto.BatchEvalResult{}, errors.New("batch exceeds ckks slot capacity")
	}
	res, err := s.base.EvalBatchSIMD(pub, qtyVecCTB64, items)
	if err != nil {
		return res, err
	}
	if s.badCount {
		res.Count = len(items) - 1
	}
	return res, nil
}

func TestBatchQuoteSlotCapacityOverflowAndErrors(t *testing.T) {
	env := newTestEnv(t)
	keys := env.activateUser(t, "alice", "profile_a")
	initial := env.topupUser(t, "alice", keys, 100000)

	if env.svc.batchSlotLimit() != defaultMaxBatchSlots {
		t.Fatalf("default batchSlotLimit = %d, want %d", env.svc.batchSlotLimit(), defaultMaxBatchSlots)
	}

	qtyCT, _ := env.client.EncryptVector(keys.ParamsB64, keys.PublicB64, []float64{1, 2})

	if rec := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           []batchQuoteItemRequest{},
		QuantitiesCTB64: qtyCT,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty batch status = %d, want 400", rec.Code)
	}

	if rec := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           []batchQuoteItemRequest{{ProductID: "PRD-001", DiscountCode: "INVALID"}},
		QuantitiesCTB64: qtyCT,
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown discount status = %d, want 404", rec.Code)
	}

	overflowDefault := make([]batchQuoteItemRequest, defaultMaxBatchSlots+1)
	for i := range overflowDefault {
		overflowDefault[i] = batchQuoteItemRequest{ProductID: "PRD-001", DiscountCode: "NONE"}
	}
	if rec := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           overflowDefault,
		QuantitiesCTB64: qtyCT,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("overflow default maxBatchSlots status = %d, want 400", rec.Code)
	}

	env.svc.maxBatchSlots = 8
	nineItems := make([]batchQuoteItemRequest, 9)
	for i := range nineItems {
		nineItems[i] = batchQuoteItemRequest{ProductID: "PRD-001", DiscountCode: "NONE"}
	}
	if rec := env.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           nineItems,
		QuantitiesCTB64: qtyCT,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("overflow custom maxBatchSlots status = %d, want 400", rec.Code)
	}

	afterBal, _ := env.store.GetBalance(context.Background(), "alice")
	if afterBal != initial.BalanceCTB64 {
		t.Fatal("alice balance changed after rejected batch requests")
	}

	dbPath := filepath.Join(t.TempDir(), "slot_limit.db")
	slotEnv := newTestEnvWithDB(t, dbPath, slotLimitEvaluator{base: crypto.NewServerEvaluator(), maxSlots: 4})
	slotKeys := slotEnv.activateUser(t, "alice", "profile_a")
	fiveItems := make([]batchQuoteItemRequest, 5)
	for i := range fiveItems {
		fiveItems[i] = batchQuoteItemRequest{ProductID: "PRD-001", DiscountCode: "NONE"}
	}
	qty5CT, _ := slotEnv.client.EncryptVector(slotKeys.ParamsB64, slotKeys.PublicB64, []float64{1, 1, 1, 1, 1})
	if rec := slotEnv.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           fiveItems,
		QuantitiesCTB64: qty5CT,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("evaluator slot overflow status = %d, want 400", rec.Code)
	}

	badCountDB := filepath.Join(t.TempDir(), "bad_count.db")
	badCountEnv := newTestEnvWithDB(t, badCountDB, slotLimitEvaluator{base: crypto.NewServerEvaluator(), maxSlots: 8, badCount: true})
	badCountKeys := badCountEnv.activateUser(t, "alice", "profile_a")
	badCountQtyCT, _ := badCountEnv.client.EncryptVector(badCountKeys.ParamsB64, badCountKeys.PublicB64, []float64{1, 2})
	if rec := badCountEnv.doJSON(t, http.MethodPost, "/batch-quote", batchQuoteRequest{
		UserID:          "alice",
		Items:           []batchQuoteItemRequest{{ProductID: "PRD-001", DiscountCode: "NONE"}, {ProductID: "PRD-002", DiscountCode: "NONE"}},
		QuantitiesCTB64: badCountQtyCT,
	}); rec.Code != http.StatusInternalServerError {
		t.Fatalf("evaluator count mismatch status = %d, want 500", rec.Code)
	}
}
