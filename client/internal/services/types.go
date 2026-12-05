package services

import (
	"tugas4-ckks-store/client/internal/remote"
	"tugas4-ckks-store/client/internal/storage"
	"tugas4-ckks-store/crypto"
)

const MaxBackupSize = storage.MaxBackupSize

type ProblemKind uint8

const (
	InvalidInput ProblemKind = iota
	NotFound
	Conflict
	StoreUnavailable
	StoreFailure
	Internal
)

type Problem struct {
	Kind      ProblemKind
	Message   string
	Uncertain bool
}

type AccountInfo struct {
	UserID            string `json:"user_id"`
	Profile           string `json:"profile"`
	Slots             int    `json:"slots"`
	PendingActivation bool   `json:"pending_activation"`
}

type ProfileInfo struct {
	Name  string `json:"name"`
	Slots int    `json:"slots"`
}

type ProfilesResult struct {
	DefaultProfile string        `json:"default_profile"`
	Profiles       []ProfileInfo `json:"profiles"`
}

type Amount struct {
	Value   float64 `json:"value"`
	Preview string  `json:"preview"`
}

type AccountBalance struct {
	Account AccountInfo `json:"account"`
	Balance Amount      `json:"balance"`
}

type TopupResult struct {
	Balance Amount `json:"balance"`
}

type OrderLine struct {
	ProductID    string  `json:"product_id"`
	DiscountCode string  `json:"discount_code"`
	Quantity     float64 `json:"quantity"`
}

type Receipt struct {
	ID      string `json:"transaction_id"`
	Bill    Amount `json:"bill"`
	Balance Amount `json:"balance"`
}

type Quote struct {
	Bills   []float64 `json:"bills"`
	Preview string    `json:"preview"`
}

type TransactionDetails struct {
	Product  string  `json:"product"`
	Quantity float64 `json:"quantity"`
	Discount string  `json:"discount"`
}

type Transaction struct {
	ID              string              `json:"transaction_id"`
	MetadataPreview string              `json:"metadata_preview"`
	Bill            *Amount             `json:"bill,omitempty"`
	Details         *TransactionDetails `json:"details,omitempty"`
}

type amountLimits struct {
	scalar float64
	packed float64
}

type Service struct {
	accounts *storage.Store
	upstream *remote.Client
	profiles crypto.ProfilesFile
	crypto   crypto.ClientCrypto
}
