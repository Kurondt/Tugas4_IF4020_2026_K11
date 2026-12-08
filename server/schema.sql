CREATE TABLE IF NOT EXISTS accounts (
	user_id TEXT PRIMARY KEY,
	params_b64 TEXT NOT NULL,
	public_key_b64 TEXT NOT NULL,
	relin_key_b64 TEXT NOT NULL,
	balance_ct_b64 TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS transactions (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	transaction_id TEXT NOT NULL UNIQUE,
	user_id TEXT NOT NULL,
	metadata_ct_b64 TEXT NOT NULL,
	bill_ct_b64 TEXT NOT NULL,
	created_at TEXT NOT NULL,
	FOREIGN KEY (user_id) REFERENCES accounts(user_id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_transactions_user_seq ON transactions(user_id, seq);
