package storage

import (
	"sync"

	"tugas4-ckks-store/crypto"
)

type AccountInfo struct {
	UserID            string `json:"user_id"`
	Profile           string `json:"profile"`
	Slots             int    `json:"slots"`
	PendingActivation bool   `json:"pending_activation"`
}

type Account struct {
	AccountInfo
	Keys               crypto.KeyBundle `json:"keys"`
	InitialBalance     string           `json:"initial_balance_ct_b64,omitempty"`
	ActivationRejected bool             `json:"activation_rejected,omitempty"`
}

type Store struct {
	dir   string
	mu    sync.Mutex
	locks map[string]*accountLock
}

type accountLock struct {
	mu    sync.Mutex
	users int
}

type BackupManifest struct {
	Version        int    `json:"version"`
	Library        string `json:"library"`
	UserID         string `json:"user_id"`
	Profile        string `json:"profile"`
	InitialBalance string `json:"initial_balance_ct_b64,omitempty"`
}
