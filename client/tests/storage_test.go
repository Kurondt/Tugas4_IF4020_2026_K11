package client_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tugas4-ckks-store/client/internal/storage"
	"tugas4-ckks-store/crypto"
)

func TestAccountLockIsScopedToOneAccount(t *testing.T) {
	store := &storage.Store{}
	unlockAlice := store.Lock("alice")
	defer func() {
		if unlockAlice != nil {
			unlockAlice()
		}
	}()
	bob := make(chan struct{})
	go func() {
		defer store.Lock("bob")()
		close(bob)
	}()
	select {
	case <-bob:
	case <-time.After(time.Second):
		t.Fatal("Alice's operation blocked Bob's account")
	}
	alice := make(chan struct{})
	go func() {
		defer store.Lock("alice")()
		close(alice)
	}()
	select {
	case <-alice:
		t.Fatal("Two operations acquired the same account lock")
	default:
	}
	unlockAlice()
	unlockAlice = nil
	select {
	case <-alice:
	case <-time.After(time.Second):
		t.Fatal("Alice's second operation could not proceed after the lock was released")
	}
}

func TestExistingAccountFilesAndVersionOneBackups(t *testing.T) {
	// These fixtures use the pre-refactor field names and opaque artifact contents.
	const userID = "legacy-account"
	const accountJSON = `{"user_id":"legacy-account","profile":"profile_a","slots":4096,"pending_activation":true,"keys":{"params_b64":"cA==","secret_b64":"cw==","public_b64":"aw==","relin_b64":"cg=="},"initial_balance_ct_b64":"Yw=="}`
	expected := crypto.KeyBundle{ParamsB64: "cA==", SecretB64: "cw==", PublicB64: "aw==", RelinB64: "cg=="}
	dir := t.TempDir()
	file := filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(userID))))
	if err := os.WriteFile(file, []byte(accountJSON), 0600); err != nil {
		t.Fatal(err)
	}
	accounts, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	account, err := accounts.Get(userID)
	if err != nil || account.UserID != userID || account.Profile != "profile_a" ||
		account.Slots != 4096 || !account.PendingActivation || account.ActivationRejected ||
		account.Keys != expected || account.InitialBalance != "Yw==" {
		t.Fatalf("existing account did not load as expected: %v", err)
	}

	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	for name, content := range map[string]string{
		"manifest.json": `{"version":1,"library":"lattigo/v6.2.0","user_id":"legacy-account","profile":"profile_a","initial_balance_ct_b64":"Yw=="}`,
		"params.bin":    "p",
		"secret.key":    "s",
		"public.key":    "k",
		"relin.key":     "r",
	} {
		entry, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	manifest, keys, err := storage.DecodeBackup(data.Bytes())
	if err != nil || manifest.UserID != userID || manifest.Profile != "profile_a" ||
		manifest.InitialBalance != "Yw==" || keys != expected {
		t.Fatalf("existing ZIP did not decode as expected: %v", err)
	}
}
