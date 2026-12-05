# CKKS Store frontend

The Vue interface uses the local Go client's `/local` API. The Go client serves the compiled site and performs CKKS encryption and decryption on the user's device.

## Development

From the repository root, start the Go client with `go run ./client`. Set `SERVER_URL` if the store server uses an address other than `http://localhost:8080`. In another terminal, start Vite.

```sh
npm --prefix client/frontend ci
npm --prefix client/frontend run dev -- --host 127.0.0.1
```

Open `http://127.0.0.1:5173`. Vite proxies `/local` to `http://127.0.0.1:3000`. Set `CKKS_CLIENT_URL` before starting Vite if the Go client uses a different port.

## Tests

```sh
npm --prefix client/frontend run test:unit -- --run
npm --prefix client/frontend run build
npm --prefix client/frontend exec -- playwright install chromium
npm --prefix client/frontend run test:e2e
```

Playwright starts the Go client with an isolated, test-only store using real Lattigo CKKS. To run one browser configuration, pass `-- --project=desktop` or `-- --project=mobile` to `test:e2e`. See the [project README](../../README.md) for account backups and the store API contract.
