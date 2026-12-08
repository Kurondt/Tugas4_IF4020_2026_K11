package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
)

const defaultMaxBodyBytes = 128 << 20

type Server struct {
	svc          *StoreService
	maxBodyBytes int64
}

func NewServer(svc *StoreService) *Server {
	return &Server{
		svc:          svc,
		maxBodyBytes: defaultMaxBodyBytes,
	}
}

func (s *Server) bodyLimit() int64 {
	if s.maxBodyBytes <= 0 {
		return defaultMaxBodyBytes
	}
	return s.maxBodyBytes
}

type errorResponse struct {
	Error string `json:"error"`
}

type activateRequest struct {
	UserID              string `json:"user_id"`
	ParamsB64           string `json:"params_b64"`
	PublicKeyB64        string `json:"public_key_b64"`
	RelinKeyB64         string `json:"relin_key_b64"`
	InitialBalanceCTB64 string `json:"initial_balance_ct_b64"`
}

type activateResponse struct {
	Status       string `json:"status"`
	UserID       string `json:"user_id"`
	BalanceCTB64 string `json:"balance_ct_b64"`
}

type balanceResponse struct {
	UserID       string `json:"user_id"`
	BalanceCTB64 string `json:"balance_ct_b64"`
}

type topupRequest struct {
	UserID      string `json:"user_id"`
	AmountCTB64 string `json:"amount_ct_b64"`
}

type transactRequest struct {
	UserID        string `json:"user_id"`
	ProductID     string `json:"product_id"`
	DiscountCode  string `json:"discount_code"`
	QuantityCTB64 string `json:"quantity_ct_b64"`
	MetadataCTB64 string `json:"metadata_ct_b64"`
}

type transactResponse struct {
	TransactionID string `json:"transaction_id"`
	BillCTB64     string `json:"bill_ct_b64"`
	BalanceCTB64  string `json:"balance_ct_b64"`
}

type transactionsResponse struct {
	UserID       string              `json:"user_id"`
	Transactions []TransactionRecord `json:"transactions"`
}

type batchQuoteItemRequest struct {
	ProductID    string `json:"product_id"`
	DiscountCode string `json:"discount_code"`
}

type batchQuoteRequest struct {
	UserID          string                  `json:"user_id"`
	Items           []batchQuoteItemRequest `json:"items"`
	QuantitiesCTB64 string                  `json:"quantities_ct_b64"`
}

type batchQuoteResponse struct {
	Count      int    `json:"count"`
	BillsCTB64 string `json:"bills_ct_b64"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}

func writeServiceError(w http.ResponseWriter, err error) {
	var svcErr *ServiceError
	if errors.As(err, &svcErr) {
		switch svcErr.Kind {
		case ErrInvalidInput:
			writeError(w, http.StatusBadRequest, svcErr.Message)
		case ErrAccountNotFound, ErrProductNotFound, ErrDiscountNotFound:
			writeError(w, http.StatusNotFound, svcErr.Message)
		case ErrAccountExists:
			writeError(w, http.StatusConflict, svcErr.Message)
		default:
			writeError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}
	writeError(w, http.StatusInternalServerError, "internal server error")
}

func (s *Server) decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, "invalid request JSON")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.bodyLimit())
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return false
		}
		writeError(w, http.StatusBadRequest, "invalid request JSON")
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid request JSON")
		return false
	}
	return true
}

func parseNonNegativeIntQuery(r *http.Request, key string) (int, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return 0, nil
	}
	val, err := strconv.Atoi(raw)
	if err != nil || val < 0 {
		return 0, fmt.Errorf("invalid %s query parameter", key)
	}
	return val, nil
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /catalog", s.handleCatalog)
	mux.HandleFunc("POST /activate", s.handleActivate)
	mux.HandleFunc("GET /balance/{user_id}", s.handleBalance)
	mux.HandleFunc("POST /topup", s.handleTopup)
	mux.HandleFunc("POST /transact", s.handleTransact)
	mux.HandleFunc("GET /transactions/{user_id}", s.handleTransactions)
	mux.HandleFunc("POST /batch-quote", s.handleBatchQuote)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "server"})
}

func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(s.svc.CatalogJSON())
}

func (s *Server) handleActivate(w http.ResponseWriter, r *http.Request) {
	var req activateRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	res, err := s.svc.Activate(r.Context(), ActivateInput{
		UserID:              req.UserID,
		ParamsB64:           req.ParamsB64,
		PublicKeyB64:        req.PublicKeyB64,
		RelinKeyB64:         req.RelinKeyB64,
		InitialBalanceCTB64: req.InitialBalanceCTB64,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, activateResponse{
		Status:       "activated",
		UserID:       res.UserID,
		BalanceCTB64: res.BalanceCTB64,
	})
}

func (s *Server) handleBalance(w http.ResponseWriter, r *http.Request) {
	res, err := s.svc.CheckBalance(r.Context(), r.PathValue("user_id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, balanceResponse{
		UserID:       res.UserID,
		BalanceCTB64: res.BalanceCTB64,
	})
}

func (s *Server) handleTopup(w http.ResponseWriter, r *http.Request) {
	var req topupRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	res, err := s.svc.Topup(r.Context(), TopupInput{
		UserID:      req.UserID,
		AmountCTB64: req.AmountCTB64,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("X-Eval-Time-Ns", strconv.FormatInt(res.EvalTimeNs, 10))
	writeJSON(w, http.StatusOK, balanceResponse{
		UserID:       res.UserID,
		BalanceCTB64: res.BalanceCTB64,
	})
}

func (s *Server) handleTransact(w http.ResponseWriter, r *http.Request) {
	var req transactRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	res, err := s.svc.Transact(r.Context(), TransactInput{
		UserID:        req.UserID,
		ProductID:     req.ProductID,
		DiscountCode:  req.DiscountCode,
		QuantityCTB64: req.QuantityCTB64,
		MetadataCTB64: req.MetadataCTB64,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("X-Eval-Time-Ns", strconv.FormatInt(res.EvalTimeNs, 10))
	writeJSON(w, http.StatusOK, transactResponse{
		TransactionID: res.TransactionID,
		BillCTB64:     res.BillCTB64,
		BalanceCTB64:  res.BalanceCTB64,
	})
}

func (s *Server) handleTransactions(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("user_id")
	limit, err := parseNonNegativeIntQuery(r, "limit")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	offset, err := parseNonNegativeIntQuery(r, "offset")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	records, err := s.svc.GetTransactions(r.Context(), userID, limit, offset)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, transactionsResponse{
		UserID:       userID,
		Transactions: records,
	})
}

func (s *Server) handleBatchQuote(w http.ResponseWriter, r *http.Request) {
	var req batchQuoteRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	items := make([]BatchQuoteItemInput, len(req.Items))
	for i, it := range req.Items {
		items[i] = BatchQuoteItemInput{
			ProductID:    it.ProductID,
			DiscountCode: it.DiscountCode,
		}
	}
	res, err := s.svc.BatchQuote(r.Context(), BatchQuoteInput{
		UserID:          req.UserID,
		Items:           items,
		QuantitiesCTB64: req.QuantitiesCTB64,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("X-Eval-Time-Ns", strconv.FormatInt(res.EvalTimeNs, 10))
	writeJSON(w, http.StatusOK, batchQuoteResponse{
		Count:      res.Count,
		BillsCTB64: res.BillsCTB64,
	})
}
