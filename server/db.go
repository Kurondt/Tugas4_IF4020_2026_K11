package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"tugas4-ckks-store/crypto"
)

var (
	ErrAccountNotFound = errors.New("account not found")
	ErrAccountExists   = errors.New("account already exists")
)

type Account struct {
	UserID       string
	ParamsB64    string
	PublicKeyB64 string
	RelinKeyB64  string
	BalanceCTB64 string
}

func (a Account) PublicArtifacts() crypto.PublicArtifacts {
	return crypto.PublicArtifacts{
		ParamsB64: a.ParamsB64,
		PublicB64: a.PublicKeyB64,
		RelinB64:  a.RelinKeyB64,
	}
}

type TransactionRecord struct {
	TransactionID string `json:"transaction_id"`
	MetadataCTB64 string `json:"metadata_ct_b64"`
	BillCTB64     string `json:"bill_ct_b64"`
}

type Store struct {
	db *sql.DB
}

func loadSchemaSQL() (string, error) {
	candidates := []string{}
	if envPath := os.Getenv("SCHEMA_PATH"); envPath != "" {
		candidates = append(candidates, envPath)
	}
	candidates = append(candidates, "server/schema.sql", "schema.sql")
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		candidates = append(
			candidates,
			filepath.Join(exeDir, "schema.sql"),
			filepath.Join(exeDir, "..", "server", "schema.sql"),
		)
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err == nil {
			return string(raw), nil
		}
	}
	return "", errors.New("schema.sql not found")
}

func NewStore(dbPath string) (*Store, error) {
	if dbPath == "" {
		return nil, errors.New("empty db path")
	}
	schemaSQL, err := loadSchemaSQL()
	if err != nil {
		return nil, fmt.Errorf("load schema: %w", err)
	}
	if dbPath != ":memory:" {
		dir := filepath.Dir(dbPath)
		if dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db dir: %w", err)
			}
		}
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	}
	if dbPath != ":memory:" {
		pragmas = append(pragmas, "PRAGMA journal_mode = WAL;")
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec pragma %q: %w", p, err)
		}
	}
	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func (s *Store) CreateAccount(ctx context.Context, acc Account) error {
	now := nowUTC()
	res, err := s.db.ExecContext(
		ctx,
		`INSERT INTO accounts (user_id, params_b64, public_key_b64, relin_key_b64, balance_ct_b64, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(user_id) DO NOTHING`,
		acc.UserID,
		acc.ParamsB64,
		acc.PublicKeyB64,
		acc.RelinKeyB64,
		acc.BalanceCTB64,
		now,
		now,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrAccountExists
	}
	return nil
}

func (s *Store) GetAccount(ctx context.Context, userID string) (Account, error) {
	var acc Account
	err := s.db.QueryRowContext(
		ctx,
		`SELECT user_id, params_b64, public_key_b64, relin_key_b64, balance_ct_b64
		 FROM accounts WHERE user_id = ?`,
		userID,
	).Scan(&acc.UserID, &acc.ParamsB64, &acc.PublicKeyB64, &acc.RelinKeyB64, &acc.BalanceCTB64)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrAccountNotFound
	}
	if err != nil {
		return Account{}, err
	}
	return acc, nil
}

func (s *Store) GetBalance(ctx context.Context, userID string) (string, error) {
	var balanceCT string
	err := s.db.QueryRowContext(
		ctx,
		`SELECT balance_ct_b64 FROM accounts WHERE user_id = ?`,
		userID,
	).Scan(&balanceCT)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrAccountNotFound
	}
	if err != nil {
		return "", err
	}
	return balanceCT, nil
}

func (s *Store) GetPublicArtifacts(ctx context.Context, userID string) (crypto.PublicArtifacts, error) {
	var pub crypto.PublicArtifacts
	err := s.db.QueryRowContext(
		ctx,
		`SELECT params_b64, public_key_b64, relin_key_b64 FROM accounts WHERE user_id = ?`,
		userID,
	).Scan(&pub.ParamsB64, &pub.PublicB64, &pub.RelinB64)
	if errors.Is(err, sql.ErrNoRows) {
		return crypto.PublicArtifacts{}, ErrAccountNotFound
	}
	if err != nil {
		return crypto.PublicArtifacts{}, err
	}
	return pub, nil
}

func (s *Store) AccountExists(ctx context.Context, userID string) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(
		ctx,
		`SELECT 1 FROM accounts WHERE user_id = ?`,
		userID,
	).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) UpdateBalance(ctx context.Context, userID, balanceCTB64 string) error {
	res, err := s.db.ExecContext(
		ctx,
		`UPDATE accounts SET balance_ct_b64 = ?, updated_at = ? WHERE user_id = ?`,
		balanceCTB64,
		nowUTC(),
		userID,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrAccountNotFound
	}
	return nil
}

func (s *Store) CommitTransaction(ctx context.Context, userID, newBalanceCTB64 string, rec TransactionRecord) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := nowUTC()
	res, err := tx.ExecContext(
		ctx,
		`UPDATE accounts SET balance_ct_b64 = ?, updated_at = ? WHERE user_id = ?`,
		newBalanceCTB64,
		now,
		userID,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrAccountNotFound
	}
	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO transactions (transaction_id, user_id, metadata_ct_b64, bill_ct_b64, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		rec.TransactionID,
		userID,
		rec.MetadataCTB64,
		rec.BillCTB64,
		now,
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListTransactions(ctx context.Context, userID string, limit, offset int) ([]TransactionRecord, error) {
	exists, err := s.AccountExists(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrAccountNotFound
	}
	var rows *sql.Rows
	if limit > 0 {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT transaction_id, metadata_ct_b64, bill_ct_b64
			 FROM transactions WHERE user_id = ? ORDER BY seq ASC LIMIT ? OFFSET ?`,
			userID,
			limit,
			offset,
		)
	} else if offset > 0 {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT transaction_id, metadata_ct_b64, bill_ct_b64
			 FROM transactions WHERE user_id = ? ORDER BY seq ASC LIMIT -1 OFFSET ?`,
			userID,
			offset,
		)
	} else {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT transaction_id, metadata_ct_b64, bill_ct_b64
			 FROM transactions WHERE user_id = ? ORDER BY seq ASC`,
			userID,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := make([]TransactionRecord, 0)
	for rows.Next() {
		var rec TransactionRecord
		if err := rows.Scan(&rec.TransactionID, &rec.MetadataCTB64, &rec.BillCTB64); err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}
