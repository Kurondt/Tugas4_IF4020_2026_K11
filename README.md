# Tugas 4 IF4020 Kriptografi — CKKS Encrypted Online Store

Implementasi sistem transaksi toko daring berbasis **Fully Homomorphic Encryption (FHE) CKKS** (Go + Lattigo) dengan dua proses terpisah. `client` menjalankan klien lokal beserta antarmuka web, sedangkan `server` menjalankan layanan toko di cloud.

---

## 1. Struktur Folder & Pembagian Tugas

```
├── crypto/      # [Orang 1] Interface CKKS, implementasi Lattigo, mock, contract test, benchmark
├── server/      # [Orang 2] Store REST API (:8080), validasi, persistent storage (SQLite)
├── client/      # [Orang 3] Local Go Client Service (:3000), key export/import, Web GUI (client/frontend/)
├── config/      # Konfigurasi 2 profil CKKS (ckks_profiles.json) & katalog/diskon (catalog.json)
├── Makefile     # Workflow compile, build, test, run
└── docker-compose.yml
```

---

## 2. Kontrak Interface Kripto (`crypto/`)

Semua data biner (parameter, kunci, *ciphertext*) dipertukarkan sebagai **string Base64 standar** di batas *interface*. `ServerEvaluator` tidak pernah menerima `SecretKey` dan tidak memiliki fungsi dekripsi.

### `ClientCrypto` (`crypto/client_interface.go`)
- `GenerateKeys(profile ProfileConfig) (KeyBundle, error)`
- `EncryptScalar(paramsB64, publicB64 string, value float64) (string, error)`
- `EncryptVector(paramsB64, publicB64 string, values []float64) (string, error)`
- `DecryptScalar(paramsB64, secretB64, ctB64 string) (float64, error)`
- `DecryptVector(paramsB64, secretB64, ctB64 string, length int) ([]float64, error)`

### `ServerEvaluator` (`crypto/server_interface.go`)
- `ValidateArtifacts(pub PublicArtifacts) error`
- `ValidateCiphertext(paramsB64, ctB64 string) error`
- `EvalTopup(pub PublicArtifacts, balanceCTB64, topupCTB64 string) (TopupEvalResult, error)`
- `EvalTransact(pub PublicArtifacts, balanceCTB64, qtyCTB64 string, price, discountRate, fixedCut float64) (TransactEvalResult, error)`
- `EvalBatchSIMD(pub PublicArtifacts, qtyVecCTB64 string, items []BatchItem) (BatchEvalResult, error)` *(Bonus +7)*

> `server` cukup memanggil `crypto.NewServerEvaluator()` dan `client` cukup memanggil `crypto.NewClientCrypto()`. Implementasi di balik keduanya saat ini memakai mock internal (`crypto/mock.go`). Saat implementasi Lattigo selesai, pengembang kripto cukup mengganti return value di `NewClientCrypto()` dan `NewServerEvaluator()` tanpa mengubah kode di `server/` maupun `client/`.

---

## 3. Kontrak REST API `server` (`:8080`)

Status kode konsisten:
- `200 OK` / `201 Created`: Berhasil.
- `400 Bad Request`: JSON/tipe data salah, Base64 rusak, deserialisasi gagal, atau konteks tidak cocok (tanpa mengubah DB).
- `404 Not Found`: `user_id`, `product_id`, atau `discount_code` tidak ditemukan / akun belum aktif.

### 3.1 `POST /activate`
**Request:**
```json
{
	"user_id": "alice",
	"params_b64": "<base64>",
	"public_key_b64": "<base64>",
	"relin_key_b64": "<base64>",
	"initial_balance_ct_b64": "<base64>"
}
```
**Response (`201 Created`):**
```json
{
	"status": "activated",
	"user_id": "alice",
	"balance_ct_b64": "<base64>"
}
```

### 3.2 `GET /balance/{user_id}`
**Response (`200 OK`):**
```json
{
	"user_id": "alice",
	"balance_ct_b64": "<base64>"
}
```

### 3.3 `POST /topup`
**Request:**
```json
{
	"user_id": "alice",
	"amount_ct_b64": "<base64>"
}
```
**Response (`200 OK`):**
```json
{
	"user_id": "alice",
	"balance_ct_b64": "<base64>"
}
```

### 3.4 `POST /transact`
Rumus evaluasi 2 tingkat perkalian (`ct × ct` + relin + rescale):
`t = (p × q × (1 - d)) - k`, lalu `balance' = balance - t` (disimpan atomik bersama riwayat).

**Request:**
```json
{
	"user_id": "alice",
	"product_id": "PRD-001",
	"discount_code": "COMBO10",
	"quantity_ct_b64": "<base64>",
	"metadata_ct_b64": "<base64>"
}
```
*Catatan `metadata_ct_b64`: vektor numerik `[product_num_id, quantity, discount_num_id]` sesuai `config/catalog.json`.*

**Response (`200 OK`):**
```json
{
	"transaction_id": "tx-001",
	"bill_ct_b64": "<base64>",
	"balance_ct_b64": "<base64>"
}
```

### 3.5 `GET /transactions/{user_id}`
**Response (`200 OK`):**
```json
{
	"user_id": "alice",
	"transactions": [
		{
			"transaction_id": "tx-001",
			"metadata_ct_b64": "<base64>",
			"bill_ct_b64": "<base64>"
		}
	]
}
```

### 3.6 `GET /catalog`
Mengembalikan daftar produk & aturan diskon dari `config/catalog.json` (beserta pemetaan `id` ↔ `num_id`).

### 3.7 `POST /batch-quote` *(Bonus SIMD +7)*
**Request:**
```json
{
	"user_id": "alice",
	"items": [
		{ "product_id": "PRD-001", "discount_code": "COMBO10" },
		{ "product_id": "PRD-002", "discount_code": "NONE" }
	],
	"quantities_ct_b64": "<base64>"
}
```
**Response (`200 OK`):**
```json
{
	"count": 2,
	"bills_ct_b64": "<base64>"
}
```

---

## 4. Berkas Kunci Lokal (`client`)

Ekspor/impor berkas lokal di sisi klien:
- `params.bin` — parameter publik CKKS
- `secret.key` — kunci rahasia (hanya lokal, dilarang dikirim ke server)
- `public.key` — kunci publik
- `relin.key` — kunci relinearization

---

## 5. Build, Compile, Test & Run

### Lokal (via `Makefile`)

Build klien memerlukan Node.js 22.18 atau lebih baru dalam seri 22, atau Node.js 24.12 ke atas. `make run-client` membangun aplikasi Vite dan menyajikannya di `http://localhost:3000`.

```bash
make compile       # Cek kompilasi seluruh package
make test          # Jalankan unit, contract, dan crypto test (U01-U09 + SIMD + accuracy chains)
make bench         # Jalankan benchmark performa (5 warmup + 30 run) & akurasi 2 profil -> benchmarks/
make build         # Build aset Vite serta bin/server dan bin/client
make run           # Jalankan server (:8080) & client (:3000) bersamaan
make run-server    # Jalankan server saja (:8080)
make run-client    # Jalankan client saja (:3000)
```

---

## 6. Pustaka Kripto & Parameter CKKS

- **Pustaka FHE**: `github.com/tuneinsight/lattigo/v6` versi **v6.2.0** (Go `1.24+`, optimasi NTT dan pemeriksaan keamanan bawaan aktif).
- **Dokumentasi**: https://pkg.go.dev/github.com/tuneinsight/lattigo/v6
- **Profil Parameter (`config/ckks_profiles.json`)**:
  - `profile_a` *(default)*: `log_n = 13` ($N = 8192$, 4096 slot), `log_q = [55, 40, 40]`, `log_p = [55]`, `log_default_scale = 40` ($\Delta = 2^{40}$, kedalaman perkalian = 2, $\log_2(QP) = 190 \le 218$ untuk keamanan RLWE 128-bit).
  - `profile_b`: `log_n = 14` ($N = 16384$, 8192 slot), `log_q = [60, 45, 45, 45]`, `log_p = [60]`, `log_default_scale = 45` ($\Delta = 2^{45}$, kedalaman perkalian = 3, $\log_2(QP) = 255 \le 438$ untuk keamanan RLWE 128-bit).
- **Pengujian & Benchmark**:
  - `go test -v ./crypto/... ./cmd/bench/...` menjalankan skenario U01–U09, uji kedalaman perkalian, *tampering*, isolasi kunci, Bonus SIMD (2 & 8 item), serta 5 rangkaian transaksi berurutan pada kedua profil.
  - `make bench` menghasilkan data mentah CSV/JSON dan ringkasan di folder `benchmarks/`. Untuk benchmark *end-to-end* HTTP + SQLite saat server berjalan di `:8080`, jalankan:
    ```bash
    go run ./cmd/bench -out-dir benchmarks -warmup 5 -runs 30 -server-url http://localhost:8080
    ```

### Docker
```bash
make docker-up     # Build & jalankan server (:8080) + client (:3000)
make docker-down   # Hentikan container
```
