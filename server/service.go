package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"
	"unicode"

	"tugas4-ckks-store/crypto"
)

const (
	maxUserIDLength      = 128
	userLockStripes      = 64
	defaultMaxBatchSlots = 8192
)

var (
	ErrInvalidInput     = errors.New("invalid input")
	ErrProductNotFound  = errors.New("product not found")
	ErrDiscountNotFound = errors.New("discount code not found")
)

type ServiceError struct {
	Kind    error
	Message string
}

func (e *ServiceError) Error() string {
	return e.Message
}

func (e *ServiceError) Unwrap() error {
	return e.Kind
}

func invalidInput(msg string) error {
	return &ServiceError{Kind: ErrInvalidInput, Message: msg}
}

func notFoundError(kind error, msg string) error {
	return &ServiceError{Kind: kind, Message: msg}
}

func conflictError(msg string) error {
	return &ServiceError{Kind: ErrAccountExists, Message: msg}
}

type ActivateInput struct {
	UserID              string
	ParamsB64           string
	PublicKeyB64        string
	RelinKeyB64         string
	InitialBalanceCTB64 string
}

type ActivateResult struct {
	UserID       string
	BalanceCTB64 string
}

type BalanceResult struct {
	UserID       string
	BalanceCTB64 string
}

type TopupInput struct {
	UserID      string
	AmountCTB64 string
}

type TopupResult struct {
	UserID       string
	BalanceCTB64 string
	EvalTimeNs   int64
}

type TransactInput struct {
	UserID        string
	ProductID     string
	DiscountCode  string
	QuantityCTB64 string
	MetadataCTB64 string
}

type TransactResult struct {
	TransactionID string
	BillCTB64     string
	BalanceCTB64  string
	EvalTimeNs    int64
}

type BatchQuoteItemInput struct {
	ProductID    string
	DiscountCode string
}

type BatchQuoteInput struct {
	UserID          string
	Items           []BatchQuoteItemInput
	QuantitiesCTB64 string
}

type BatchQuoteResult struct {
	Count      int
	BillsCTB64 string
	EvalTimeNs int64
}

type StoreService struct {
	eval          crypto.ServerEvaluator
	store         *Store
	catalog       *Catalog
	maxBatchSlots int
	locks         [userLockStripes]sync.Mutex
}

func NewStoreService(eval crypto.ServerEvaluator, store *Store, catalog *Catalog) *StoreService {
	return &StoreService{
		eval:          eval,
		store:         store,
		catalog:       catalog,
		maxBatchSlots: defaultMaxBatchSlots,
	}
}

func (svc *StoreService) batchSlotLimit() int {
	if svc.maxBatchSlots <= 0 {
		return defaultMaxBatchSlots
	}
	return svc.maxBatchSlots
}

func (svc *StoreService) lockUser(userID string) func() {
	h := fnv.New32a()
	_, _ = h.Write([]byte(userID))
	idx := h.Sum32() % userLockStripes
	svc.locks[idx].Lock()
	return svc.locks[idx].Unlock
}

func validateUserID(userID string) error {
	if userID == "" || len(userID) > maxUserIDLength {
		return invalidInput("invalid user_id")
	}
	if strings.TrimSpace(userID) != userID {
		return invalidInput("user_id must not have leading or trailing whitespace")
	}
	for _, r := range userID {
		if unicode.IsControl(r) || r == '/' || r == '\\' || r == '?' || r == '#' {
			return invalidInput("invalid characters in user_id")
		}
	}
	return nil
}

func validateBase64(field, val string) error {
	if val == "" {
		return invalidInput(fmt.Sprintf("%s is required", field))
	}
	if strings.ContainsAny(val, "\r\n") {
		return invalidInput(fmt.Sprintf("%s contains invalid line breaks", field))
	}
	raw, err := base64.StdEncoding.DecodeString(val)
	if err != nil || len(raw) == 0 {
		return invalidInput(fmt.Sprintf("%s is not valid base64", field))
	}
	return nil
}

func generateTransactionID() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "tx-" + hex.EncodeToString(buf), nil
}

func (svc *StoreService) CatalogJSON() []byte {
	return svc.catalog.RawJSON()
}

func (svc *StoreService) Activate(ctx context.Context, in ActivateInput) (ActivateResult, error) {
	if err := validateUserID(in.UserID); err != nil {
		return ActivateResult{}, err
	}
	b64Fields := []struct {
		name string
		val  string
	}{
		{"params_b64", in.ParamsB64},
		{"public_key_b64", in.PublicKeyB64},
		{"relin_key_b64", in.RelinKeyB64},
		{"initial_balance_ct_b64", in.InitialBalanceCTB64},
	}
	for _, f := range b64Fields {
		if err := validateBase64(f.name, f.val); err != nil {
			return ActivateResult{}, err
		}
	}
	pub := crypto.PublicArtifacts{
		ParamsB64: in.ParamsB64,
		PublicB64: in.PublicKeyB64,
		RelinB64:  in.RelinKeyB64,
	}
	if err := svc.eval.ValidateArtifacts(pub); err != nil {
		return ActivateResult{}, invalidInput("invalid public cryptographic artifacts")
	}
	if err := svc.eval.ValidateCiphertext(in.ParamsB64, in.InitialBalanceCTB64); err != nil {
		return ActivateResult{}, invalidInput("invalid initial balance ciphertext")
	}
	unlock := svc.lockUser(in.UserID)
	defer unlock()
	err := svc.store.CreateAccount(ctx, Account{
		UserID:       in.UserID,
		ParamsB64:    in.ParamsB64,
		PublicKeyB64: in.PublicKeyB64,
		RelinKeyB64:  in.RelinKeyB64,
		BalanceCTB64: in.InitialBalanceCTB64,
	})
	if errors.Is(err, ErrAccountExists) {
		return ActivateResult{}, conflictError("account already activated")
	}
	if err != nil {
		return ActivateResult{}, err
	}
	return ActivateResult{
		UserID:       in.UserID,
		BalanceCTB64: in.InitialBalanceCTB64,
	}, nil
}

func (svc *StoreService) CheckBalance(ctx context.Context, userID string) (BalanceResult, error) {
	if err := validateUserID(userID); err != nil {
		return BalanceResult{}, err
	}
	balanceCT, err := svc.store.GetBalance(ctx, userID)
	if errors.Is(err, ErrAccountNotFound) {
		return BalanceResult{}, notFoundError(ErrAccountNotFound, "account not found")
	}
	if err != nil {
		return BalanceResult{}, err
	}
	return BalanceResult{
		UserID:       userID,
		BalanceCTB64: balanceCT,
	}, nil
}

func (svc *StoreService) Topup(ctx context.Context, in TopupInput) (TopupResult, error) {
	if err := validateUserID(in.UserID); err != nil {
		return TopupResult{}, err
	}
	if err := validateBase64("amount_ct_b64", in.AmountCTB64); err != nil {
		return TopupResult{}, err
	}
	unlock := svc.lockUser(in.UserID)
	defer unlock()
	acc, err := svc.store.GetAccount(ctx, in.UserID)
	if errors.Is(err, ErrAccountNotFound) {
		return TopupResult{}, notFoundError(ErrAccountNotFound, "account not found")
	}
	if err != nil {
		return TopupResult{}, err
	}
	if err := svc.eval.ValidateCiphertext(acc.ParamsB64, in.AmountCTB64); err != nil {
		return TopupResult{}, invalidInput("invalid amount ciphertext")
	}
	res, err := svc.eval.EvalTopup(acc.PublicArtifacts(), acc.BalanceCTB64, in.AmountCTB64)
	if err != nil {
		return TopupResult{}, invalidInput("homomorphic topup evaluation failed")
	}
	if res.BalanceCTB64 == "" {
		return TopupResult{}, errors.New("evaluator returned empty balance ciphertext")
	}
	if err := svc.store.UpdateBalance(ctx, acc.UserID, res.BalanceCTB64); err != nil {
		return TopupResult{}, err
	}
	return TopupResult{
		UserID:       acc.UserID,
		BalanceCTB64: res.BalanceCTB64,
		EvalTimeNs:   res.EvalTimeNs,
	}, nil
}

func (svc *StoreService) Transact(ctx context.Context, in TransactInput) (TransactResult, error) {
	if err := validateUserID(in.UserID); err != nil {
		return TransactResult{}, err
	}
	if strings.TrimSpace(in.ProductID) == "" {
		return TransactResult{}, invalidInput("product_id is required")
	}
	if err := validateBase64("quantity_ct_b64", in.QuantityCTB64); err != nil {
		return TransactResult{}, err
	}
	if err := validateBase64("metadata_ct_b64", in.MetadataCTB64); err != nil {
		return TransactResult{}, err
	}
	product, ok := svc.catalog.FindProduct(in.ProductID)
	if !ok {
		return TransactResult{}, notFoundError(ErrProductNotFound, "product not found")
	}
	discount, ok := svc.catalog.FindDiscount(in.DiscountCode)
	if !ok {
		return TransactResult{}, notFoundError(ErrDiscountNotFound, "discount code not found")
	}
	unlock := svc.lockUser(in.UserID)
	defer unlock()
	acc, err := svc.store.GetAccount(ctx, in.UserID)
	if errors.Is(err, ErrAccountNotFound) {
		return TransactResult{}, notFoundError(ErrAccountNotFound, "account not found")
	}
	if err != nil {
		return TransactResult{}, err
	}
	if err := svc.eval.ValidateCiphertext(acc.ParamsB64, in.QuantityCTB64); err != nil {
		return TransactResult{}, invalidInput("invalid quantity ciphertext")
	}
	if err := svc.eval.ValidateCiphertext(acc.ParamsB64, in.MetadataCTB64); err != nil {
		return TransactResult{}, invalidInput("invalid metadata ciphertext")
	}
	res, err := svc.eval.EvalTransact(
		acc.PublicArtifacts(),
		acc.BalanceCTB64,
		in.QuantityCTB64,
		product.Price,
		discount.Rate,
		discount.FixedCut,
	)
	if err != nil {
		return TransactResult{}, invalidInput("homomorphic transaction evaluation failed")
	}
	if res.BillCTB64 == "" || res.BalanceCTB64 == "" {
		return TransactResult{}, errors.New("evaluator returned empty transaction ciphertext")
	}
	txID, err := generateTransactionID()
	if err != nil {
		return TransactResult{}, err
	}
	rec := TransactionRecord{
		TransactionID: txID,
		MetadataCTB64: in.MetadataCTB64,
		BillCTB64:     res.BillCTB64,
	}
	if err := svc.store.CommitTransaction(ctx, acc.UserID, res.BalanceCTB64, rec); err != nil {
		return TransactResult{}, err
	}
	return TransactResult{
		TransactionID: txID,
		BillCTB64:     res.BillCTB64,
		BalanceCTB64:  res.BalanceCTB64,
		EvalTimeNs:    res.EvalTimeNs,
	}, nil
}

func (svc *StoreService) GetTransactions(ctx context.Context, userID string, limit, offset int) ([]TransactionRecord, error) {
	if err := validateUserID(userID); err != nil {
		return nil, err
	}
	if limit < 0 || offset < 0 {
		return nil, invalidInput("limit and offset must be non-negative")
	}
	records, err := svc.store.ListTransactions(ctx, userID, limit, offset)
	if errors.Is(err, ErrAccountNotFound) {
		return nil, notFoundError(ErrAccountNotFound, "account not found")
	}
	if err != nil {
		return nil, err
	}
	return records, nil
}

func (svc *StoreService) BatchQuote(ctx context.Context, in BatchQuoteInput) (BatchQuoteResult, error) {
	if err := validateUserID(in.UserID); err != nil {
		return BatchQuoteResult{}, err
	}
	if len(in.Items) == 0 {
		return BatchQuoteResult{}, invalidInput("items must not be empty")
	}
	if len(in.Items) > svc.batchSlotLimit() {
		return BatchQuoteResult{}, invalidInput("batch size exceeds slot capacity")
	}
	if err := validateBase64("quantities_ct_b64", in.QuantitiesCTB64); err != nil {
		return BatchQuoteResult{}, err
	}
	for _, it := range in.Items {
		if strings.TrimSpace(it.ProductID) == "" {
			return BatchQuoteResult{}, invalidInput("item product_id is required")
		}
	}
	pub, err := svc.store.GetPublicArtifacts(ctx, in.UserID)
	if errors.Is(err, ErrAccountNotFound) {
		return BatchQuoteResult{}, notFoundError(ErrAccountNotFound, "account not found")
	}
	if err != nil {
		return BatchQuoteResult{}, err
	}
	batchItems := make([]crypto.BatchItem, 0, len(in.Items))
	for _, it := range in.Items {
		product, ok := svc.catalog.FindProduct(it.ProductID)
		if !ok {
			return BatchQuoteResult{}, notFoundError(ErrProductNotFound, "product not found")
		}
		discount, ok := svc.catalog.FindDiscount(it.DiscountCode)
		if !ok {
			return BatchQuoteResult{}, notFoundError(ErrDiscountNotFound, "discount code not found")
		}
		batchItems = append(batchItems, crypto.BatchItem{
			Price:        product.Price,
			DiscountRate: discount.Rate,
			FixedCut:     discount.FixedCut,
		})
	}
	if err := svc.eval.ValidateCiphertext(pub.ParamsB64, in.QuantitiesCTB64); err != nil {
		return BatchQuoteResult{}, invalidInput("invalid quantities ciphertext")
	}
	res, err := svc.eval.EvalBatchSIMD(pub, in.QuantitiesCTB64, batchItems)
	if err != nil {
		return BatchQuoteResult{}, invalidInput("homomorphic batch evaluation failed")
	}
	if res.BillsCTB64 == "" || res.Count != len(batchItems) {
		return BatchQuoteResult{}, errors.New("evaluator returned invalid batch result")
	}
	return BatchQuoteResult{
		Count:      res.Count,
		BillsCTB64: res.BillsCTB64,
		EvalTimeNs: res.EvalTimeNs,
	}, nil
}
