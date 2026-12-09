# Tugas 4 IF4020 Kriptografi : CKKS Encrypted Online Store
> Sistem transaksi toko daring berbasis Fully Homomorphic Encryption (FHE) skema Cheon–Kim–Kim–Song (CKKS) dengan pemisahan ketat antara klien lokal dan server komputasi.

<br>

<div align="center">
  <h3 align="center">Tech Stack</h3>

  <p align="center">

[![Go][Go-badge]][Go-url]
[![Lattigo][Lattigo-badge]][Lattigo-url]
[![SQLite][SQLite-badge]][SQLite-url]
[![Vue.js][Vue-badge]][Vue-url]
[![TypeScript][TS-badge]][TS-url]
[![Vite][Vite-badge]][Vite-url]
[![Docker][Docker-badge]][Docker-url]

  </p>
</div>

---

### Daftar Isi <a name="daftar-isi"></a>

- [Kontributor](#kontributor)
- [1. Nama dan Deskripsi Program](#nama-dan-deskripsi-program)
- [2. Teknologi yang Digunakan (Tech Stack)](#teknologi-yang-digunakan)
- [3. Dependensi](#dependensi)
- [4. Tata Cara Penggunaan GUI](#tata-cara-penggunaan-gui)
- [5. Kontrak REST API](#kontrak-rest-api)
- [6. Cara Mengulang Pengujian](#cara-mengulang-pengujian)
- [Atribusi](#atribusi)

---

### Kontributor <a name="kontributor"></a>

<div align="center" id="contributor">
  <strong>
    <h3>Kelompok 11 — IF4020 Kriptografi</h3>
    <table align="center">
      <tr align="center">
        <td><b>NIM</b></td>
        <td><b>Nama</b></td>
        <td><b>Peran</b></td>
        <td><b>GitHub</b></td>
      </tr>
      <tr align="center">
        <td>13523011</td>
        <td>Mochammad Ra'if Alkautsar</td>
        <td>Local Go Client (:3000), Key Backup, Web GUI (Vue)</td>
        <td align="center">
          <a href="https://github.com/mraifalkautsar">
            <img src="https://github.com/mraifalkautsar.png?size=96" width="48px;" alt="mraifalkautsar"/><br/>
            <sub><b>@mraifalkautsar</b></sub>
          </a>
        </td>
      </tr>
      <tr align="center">
        <td>13523028</td>
        <td>Muhammad Aditya Rahmadeni</td>
        <td>Backend Store REST API (:8080), SQLite WAL, SIMD Endpoint</td>
        <td align="center">
          <a href="https://github.com/Kurondt">
            <img src="https://github.com/Kurondt.png?size=96" width="48px;" alt="Kurondt"/><br/>
            <sub><b>@Kurondt</b></sub>
          </a>
        </td>
      </tr>
      <tr align="center">
        <td>13523085</td>
        <td>Muhammad Jibril Ibrahim</td>
        <td>Modul Kriptografi CKKS (Lattigo v6), Profil Parameter, Benchmark</td>
        <td align="center">
          <a href="https://github.com/BoredAngel">
            <img src="https://github.com/BoredAngel.png?size=96" width="48px;" alt="BoredAngel"/><br/>
            <sub><b>@BoredAngel</b></sub>
          </a>
        </td>
      </tr>
    </table>
  </strong>
</div>

<br>

---

### 1. Nama dan Deskripsi Program <a name="nama-dan-deskripsi-program"></a>

**CKKS Encrypted Online Store** adalah implementasi Tugas 4 mata kuliah **IF4020 Kriptografi** di [Institut Teknologi Bandung](https://itb.ac.id) berupa sistem transaksi toko daring berbasis **leveled CKKS** (*Cheon–Kim–Kim–Song*).

Aplikasi dipisahkan menjadi dua proses independen untuk menegakkan batas kepercayaan (*trust boundary*):

- **`client` (`:3000`)** — berjalan lokal di perangkat pengguna. Bertanggung jawab membangkitkan pasangan kunci, menyimpan dan mencadangkan `secret.key`, mengenkripsi masukan, mendekripsi saldo/tagihan/riwayat, serta menyajikan antarmuka web.
- **`server` (`:8080`)** — layanan toko daring (*honest-but-curious*). Hanya menerima parameter publik, kunci publik, *relinearization key*, dan *ciphertext* berkode Base64 standar. Server mengevaluasi penambahan saldo, perhitungan tagihan dengan diskon katalog, dan fitur bonus *SIMD batching* langsung di atas *ciphertext* lalu menyimpannya ke SQLite tanpa pernah memegang `secret_key` ataupun mencatat nilai sensitif dalam bentuk *plaintext*.

#### Struktur Direktori

```text
├── crypto/       # Kontrak ClientCrypto & ServerEvaluator, implementasi Lattigo v6, profil, uji batas keamanan
├── server/       # Layanan Store REST API (:8080), validasi & hardening HTTP, SQLite WAL, SIMD batching
├── client/       # Local Go Client Service (:3000), ekspor/impor arsip kunci ZIP, Web GUI (client/frontend/)
├── cmd/bench/    # Suite benchmark performa (warmup + 30 run), akurasi 5 rangkaian, E2E HTTP, dan SIMD
├── benchmarks/   # Hasil raw data benchmark (CSV, JSON, dan ringkasan Markdown)
├── config/       # Konfigurasi profil CKKS (ckks_profiles.json) dan katalog/diskon (catalog.json)
├── docs/laporan/ # Sumber LaTeX laporan Tugas 4 beserta diagram dan tangkapan layar
├── Makefile      # Otomasi compile, test, bench, build, run, dan Docker
└── docker-compose.yml
```

#### Profil Parameter CKKS (`config/ckks_profiles.json`)

| Parameter | `profile_a` *(default)* | `profile_b` |
| --- | --- | --- |
| Derajat polinomial ($N$) | $2^{13} = 8.192$ (`log_n = 13`) | $2^{14} = 16.384$ (`log_n = 14`) |
| Kapasitas slot SIMD ($N/2$) | 4.096 slot | 8.192 slot |
| Rantai modulus (`log_q`) | `[55, 40, 40]` | `[60, 45, 45, 45]` |
| Modulus bantu (`log_p`) | `[55]` | `[60]` |
| Faktor skala ($\Delta$) | $2^{40}$ | $2^{45}$ |
| Kedalaman perkalian | 2 | 3 |
| Keamanan RLWE | 128-bit ($\log_2(QP) = 190 \le 218$) | 128-bit ($\log_2(QP) = 255 \le 438$) |
| Batas magnitudo klien | `500.000` | `5.000.000` |

---

### 2. Teknologi yang Digunakan (Tech Stack) <a name="teknologi-yang-digunakan"></a>

| Komponen | Teknologi | Peran |
| --- | --- | --- |
| Bahasa Backend, Client, & Kripto | **Go (`1.24+`)** | Layanan HTTP `net/http`, konkurensi *goroutine*, dan kompilasi biner statis (`CGO_ENABLED=0`) |
| Pustaka FHE CKKS | **Lattigo v6 (`v6.2.0`)** | Implementasi RNS-CKKS dengan optimasi NTT dan pemeriksaan keamanan parameter bawaan |
| Basis Data Persisten | **SQLite (`modernc.org/sqlite`)** | Penyimpanan persisten akun & riwayat *ciphertext* (mode WAL, `foreign_keys=ON`, tanpa CGO) |
| Antarmuka Web (GUI) | **Vue 3 + TypeScript + Pinia + Vue Router + Vite** | Antarmuka pengguna responsif untuk manajemen akun, dompet, katalog belanja, riwayat, dan *batch quote* |
| Pengujian Frontend | **Vitest & Playwright** | Pengujian unit komponen Vue dan pengujian *end-to-end* peramban desktop/ponsel |
| Kontainerisasi | **Docker & Docker Compose** | Pembangunan multi-tahap (`alpine:3.21`) dan volume persisten (`backend_data`, `client_data`) |

---

### 3. Dependensi <a name="dependensi"></a>

#### Prasyarat Lingkungan
- **Go**: versi `1.24.0` atau lebih baru
- **Node.js & npm**: versi `^22.18.0` atau `>=24.12.0` (untuk membangun dan menguji Web GUI)
- **Docker & Docker Compose** *(opsional)*: untuk menjalankan kedua proses secara terkontainerisasi

#### Dependensi Go (`go.mod`)
- [`github.com/tuneinsight/lattigo/v6`](https://pkg.go.dev/github.com/tuneinsight/lattigo/v6) `v6.2.0` — skema FHE CKKS dan serialisasi artefak biner
- [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) `v1.38.2` — driver SQLite Go murni

#### Dependensi Frontend (`client/frontend/package.json`)
- **Runtime**: `vue` (`^3.5.42`), `pinia` (`^4.0.3`), `vue-router` (`^5.3.1`)
- **Build & Tooling**: `vite` (`^8.2.2`), `typescript` (`~6.0.0`), `vue-tsc` (`^3.3.11`), `eslint` (`^10.10.0`), `oxlint` (`~1.82.0`), `prettier` (`3.9.6`)
- **Pengujian**: `vitest` (`^4.1.11`), `@vue/test-utils` (`^2.5.0`), `@playwright/test` (`^1.63.0`)

---

### 4. Tata Cara Penggunaan GUI <a name="tata-cara-penggunaan-gui"></a>

#### Menjalankan Aplikasi secara Lokal
```bash
make run          # Menjalankan server (:8080) dan client (:3000) bersamaan
```
Atau jalankan masing-masing proses di terminal terpisah:
```bash
make run-server   # Backend Store REST API di http://localhost:8080
make run-client   # Build aset Vite dan jalankan client di http://localhost:3000
```

#### Menjalankan via Docker Compose
```bash
make docker-up    # Build dan jalankan container server (:8080) & client (:3000)
docker compose logs client   # Lihat URL akses bertoken untuk membuka GUI lokal
make docker-down  # Hentikan container (data tetap tersimpan di volume)
```

#### Alur Penggunaan pada Peramban (`http://localhost:3000`)
1. **Accounts** — Masukkan ID akun dan pilih profil CKKS (`profile_a` bawaan atau `profile_b`), lalu klik aktivasi. Gunakan **Open wallet** untuk membuka kembali akun yang sudah tersimpan di perangkat.
2. **Wallet** — Periksa saldo hasil dekripsi beserta cuplikan *ciphertext* Base64, lalu isi saldo (*top-up*) dalam nominal IDR (bulat maupun desimal).
3. **Shop** — Pilih produk dari katalog, masukkan kuantitas, pilih kode diskon (`NONE`, `DISC10`, `CUT500`, `COMBO10`), lalu kirim pembelian. Tagihan dan saldo baru langsung didekripsi dan ditampilkan dengan dua angka desimal.
4. **History** — Tampilkan seluruh riwayat pembelian akun. Klien mendekripsi tagihan dan vektor metadata `[product_num_id, quantity, discount_num_id]` lalu memulihkan ID produk dan diskon jika selisih dekripsi tidak melebihi `0,01` dari bilangan bulat.
5. **Batch Quotes *(Bonus SIMD)*** — Hitung beberapa penawaran tagihan sekaligus dalam satu *ciphertext* vektor tanpa mengubah saldo maupun riwayat. Baris pertama menempati slot ke-0 dan seterusnya, dengan sisa slot diisi nol (*zero padding*), hingga 4.096 baris (`profile_a`) atau 8.192 baris (`profile_b`).

#### Penyimpanan, Ekspor, dan Impor Kunci
- Klien menyimpan kunci akun di `ckks-store/accounts` pada direktori konfigurasi pengguna (mis. `~/.config/ckks-store/accounts` di Linux), atau sesuai variabel `CLIENT_DATA_DIR`, atau volume `client_data` pada Docker.
- Sebelum mengirim *top-up* atau pembelian, klien memeriksa batas magnitudo nilai (`500.000` untuk `profile_a`, `5.000.000` untuk `profile_b`). Saldo negatif tetap diperbolehkan selama masih berada dalam batas profil.
- Tombol **Export** mengunduh arsip ZIP versi 1 berisi `manifest.json` dan empat berkas biner Lattigo v6.2.0 (`params.bin`, `secret.key`, `public.key`, `relin.key`). Simpan berkas ini di tempat aman.
- Tombol **Import backup** memulihkan akun dari arsip ZIP setelah memverifikasi kecocokan profil, artefak publik, serta uji enkripsi–evaluasi–dekripsi lokal (`crypto.ValidateKeyBundle`).

---

### 5. Kontrak REST API <a name="kontrak-rest-api"></a>

Layanan `server` berjalan pada `:8080` dan mempertukarkan seluruh artefak biner dalam **string Base64 standar (RFC 4648)**.

#### Kode Status & Hardening HTTP
- `200 OK` / `201 Created`: Permintaan berhasil.
- `400 Bad Request`: JSON/tipe data salah, *field* wajib kosong, *field* asing (mis. `secret_key_b64` atau nominal *plaintext*), *trailing JSON*, Base64 rusak, atau validasi/evaluasi `ServerEvaluator` gagal (tanpa mengubah basis data).
- `404 Not Found`: Akun belum aktif (`user_id` tidak ditemukan) atau `product_id`/`discount_code` tidak terdaftar di `config/catalog.json`. Kode diskon `""` atau `"NONE"` dipetakan ke tanpa diskon (`d = 0, k = 0`).
- `409 Conflict`: `user_id` sudah aktif saat `POST /activate` dipanggil ulang (saldo dan kunci lama tetap utuh).
- `413 Payload Too Large`: Ukuran *body* melebihi batas `128 MiB` (`http.MaxBytesReader`).
- **Header & Keandalan**: Header `X-Eval-Time-Ns` disertakan pada respons `POST /topup`, `POST /transact`, dan `POST /batch-quote` untuk waktu evaluasi server murni; timeout HTTP (`ReadHeaderTimeout=10s`, `ReadTimeout=60s`, `WriteTimeout=120s`, `IdleTimeout=120s`), *graceful shutdown* 15 detik (`SIGINT`/`SIGTERM`), SQLite WAL + `foreign_keys=ON`, transaksi atomik `CommitTransaction`, *striped mutex* 64 stripe per akun, serta jaminan **zero plaintext leak** di basis data dan log server.

#### Ringkasan Endpoint

| Metode & Endpoint | Fungsi | Status Sukses |
| --- | --- | --- |
| `GET /health` | Pemeriksaan status layanan | `200 OK` |
| `GET /catalog` | Daftar produk dan aturan diskon (`id` ↔ `num_id`) | `200 OK` |
| `POST /activate` | Aktivasi akun dengan artefak publik dan saldo awal terenkripsi | `201 Created` |
| `GET /balance/{user_id}` | Mengambil *ciphertext* saldo terkini | `200 OK` |
| `POST /topup` | Menambah saldo secara homomorfik | `200 OK` |
| `POST /transact` | Evaluasi tagihan $t = (p \cdot q \cdot (1 - d)) - k$, update saldo & riwayat atomik | `200 OK` |
| `GET /transactions/{user_id}` | Riwayat transaksi terurut kronologis (`?limit=&offset=`) | `200 OK` |
| `POST /batch-quote` *(Bonus SIMD)* | Evaluasi beberapa tagihan paralel dalam satu vektor *ciphertext* tanpa ubah saldo | `200 OK` |

#### Contoh Payload Endpoint Utama

<details>
<summary><b>POST /activate</b> — Aktivasi akun baru</summary>

Request:
```json
{
  "user_id": "alice",
  "params_b64": "<base64>",
  "public_key_b64": "<base64>",
  "relin_key_b64": "<base64>",
  "initial_balance_ct_b64": "<base64>"
}
```
Response (`201 Created`):
```json
{
  "status": "activated",
  "user_id": "alice",
  "balance_ct_b64": "<base64>"
}
```
</details>

<details>
<summary><b>GET /balance/{user_id}</b> dan <b>POST /topup</b> — Cek saldo dan isi ulang</summary>

Request `POST /topup`:
```json
{
  "user_id": "alice",
  "amount_ct_b64": "<base64>"
}
```
Response (`200 OK`, disertai header `X-Eval-Time-Ns` pada `/topup`):
```json
{
  "user_id": "alice",
  "balance_ct_b64": "<base64>"
}
```
</details>

<details>
<summary><b>POST /transact</b> dan <b>GET /transactions/{user_id}</b> — Transaksi diskon dan riwayat</summary>

Request `POST /transact` (`metadata_ct_b64` berisi vektor `[product_num_id, quantity, discount_num_id]`):
```json
{
  "user_id": "alice",
  "product_id": "PRD-001",
  "discount_code": "COMBO10",
  "quantity_ct_b64": "<base64>",
  "metadata_ct_b64": "<base64>"
}
```
Response (`200 OK`, disertai header `X-Eval-Time-Ns`):
```json
{
  "transaction_id": "tx-9f3a1c8e2b4d0715",
  "bill_ct_b64": "<base64>",
  "balance_ct_b64": "<base64>"
}
```
Response `GET /transactions/{user_id}` (`200 OK`):
```json
{
  "user_id": "alice",
  "transactions": [
    {
      "transaction_id": "tx-9f3a1c8e2b4d0715",
      "metadata_ct_b64": "<base64>",
      "bill_ct_b64": "<base64>"
    }
  ]
}
```
</details>

<details>
<summary><b>POST /batch-quote</b> *(Bonus SIMD)* — Penawaran tagihan paralel</summary>

- Jumlah elemen: `1` hingga kapasitas slot akun (`4.096` untuk `profile_a`, `8.192` untuk `profile_b`; batas server dikonfigurasi via `MAX_BATCH_SLOTS`). Batch kosong atau kelebihan slot mengembalikan `400 Bad Request`.
- Slot ke-`i` pada `quantities_ct_b64` berkorespondensi 1-ke-1 dengan `items[i]` dan menghasilkan tagihan di slot ke-`i` pada `bills_ct_b64`; slot sisa (`i >= len(items)`) dipadding `0.0`.

Request:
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
Response (`200 OK`, disertai header `X-Eval-Time-Ns`):
```json
{
  "count": 2,
  "bills_ct_b64": "<base64>"
}
```
</details>

#### Kontrak Interface Kriptografi (`crypto/`)
- `ClientCrypto` (`crypto/client_interface.go`): `GenerateKeys`, `EncryptScalar`, `EncryptVector`, `DecryptScalar`, `DecryptVector`
- `ServerEvaluator` (`crypto/server_interface.go`): `ValidateArtifacts`, `ValidateCiphertext`, `EvalTopup`, `EvalTransact`, `EvalBatchSIMD` *(tidak menerima `SecretKey` dan tidak menyediakan dekripsi)*

---

### 6. Cara Mengulang Pengujian <a name="cara-mengulang-pengujian"></a>

#### Pengujian Unit, Integrasi, dan Keamanan (Go)
```bash
make compile                        # Cek kompilasi seluruh package Go
make test                           # Jalankan seluruh uji client, crypto, server, dan bench
go test -v ./server/...             # 21 suite integrasi backend (U01–U06, U08, U10, SQLite, SIMD, hardening)
go test -v ./crypto/...             # Uji unit CKKS, U07 kedalaman perkalian, U08 tampering, U09 rlk, SIMD
```

#### Pengujian Performa & Akurasi (`benchmarks/`)
```bash
# Benchmark kriptografi murni (5 warmup + 30 run) untuk profile_a & profile_b
make bench

# Benchmark lengkap termasuk waktu end-to-end HTTP + SQLite (jalankan server di :8080 terlebih dahulu)
SERVER_PORT=8080 DB_PATH=store.db CATALOG_PATH=config/catalog.json go run ./server
go run ./cmd/bench -out-dir benchmarks -warmup 5 -runs 30 -server-url http://localhost:8080
```
Keluaran *raw data* tersimpan pada `benchmarks/` (`perf_raw.csv`, `accuracy_chains.csv`, `artifact_sizes.csv`, `simd_comparison.csv`, `report.json`, dan `summary.md`).

#### Pengujian Frontend & End-to-End Peramban (Playwright)
```bash
npm --prefix client/frontend run build
npm --prefix client/frontend exec -- playwright install chromium
npm --prefix client/frontend run test:e2e
```

---

### Atribusi <a name="atribusi"></a>

Gambar pada laman **About** dibuat oleh [Yue Ma](https://unsplash.com/photos/abstract-pastel-ribbons-flowing-on-a-soft-gradient-background-XCwh6mdPGB4) dan digunakan sesuai [lisensi Unsplash](https://unsplash.com/license).

<!-- Badge & URL References -->
[Go-badge]: https://img.shields.io/badge/Go-1.24+-00ADD8?style=for-the-badge&logo=go&logoColor=white
[Go-url]: https://go.dev/
[Lattigo-badge]: https://img.shields.io/badge/Lattigo-v6.2.0-1E293B?style=for-the-badge&logo=letsencrypt&logoColor=white
[Lattigo-url]: https://pkg.go.dev/github.com/tuneinsight/lattigo/v6
[SQLite-badge]: https://img.shields.io/badge/SQLite-WAL-003B57?style=for-the-badge&logo=sqlite&logoColor=white
[SQLite-url]: https://www.sqlite.org/
[Vue-badge]: https://img.shields.io/badge/Vue.js-3.5-4FC08D?style=for-the-badge&logo=vue.js&logoColor=white
[Vue-url]: https://vuejs.org/
[TS-badge]: https://img.shields.io/badge/TypeScript-6.0-3178C6?style=for-the-badge&logo=typescript&logoColor=white
[TS-url]: https://www.typescriptlang.org/
[Vite-badge]: https://img.shields.io/badge/Vite-8.2-646CFF?style=for-the-badge&logo=vite&logoColor=white
[Vite-url]: https://vite.dev/
[Docker-badge]: https://img.shields.io/badge/Docker-Compose-2496ED?style=for-the-badge&logo=docker&logoColor=white
[Docker-url]: https://www.docker.com/
