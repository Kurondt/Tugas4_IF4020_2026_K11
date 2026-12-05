package remote

import "net/http"

type ErrorKind uint8

const (
	BadRequest ErrorKind = iota
	NotFound
	Conflict
	Unavailable
	BadGateway
	Internal
)

type Problem struct {
	Kind      ErrorKind
	Message   string
	Uncertain bool
}

type Balance struct {
	UserID     string `json:"user_id"`
	BalanceB64 string `json:"balance_ct_b64"`
}

type ActivateRequest struct {
	UserID            string `json:"user_id"`
	ParamsB64         string `json:"params_b64"`
	PublicKeyB64      string `json:"public_key_b64"`
	RelinKeyB64       string `json:"relin_key_b64"`
	InitialBalanceB64 string `json:"initial_balance_ct_b64"`
}

type TopupRequest struct {
	UserID    string `json:"user_id"`
	AmountB64 string `json:"amount_ct_b64"`
}

type PurchaseRequest struct {
	UserID       string `json:"user_id"`
	ProductID    string `json:"product_id"`
	DiscountCode string `json:"discount_code"`
	QuantityB64  string `json:"quantity_ct_b64"`
	MetadataB64  string `json:"metadata_ct_b64"`
}

type PurchaseResult struct {
	ID         string `json:"transaction_id"`
	BillB64    string `json:"bill_ct_b64"`
	BalanceB64 string `json:"balance_ct_b64"`
}

type QuoteItem struct {
	ProductID    string `json:"product_id"`
	DiscountCode string `json:"discount_code"`
}

type BatchQuoteRequest struct {
	UserID        string      `json:"user_id"`
	Items         []QuoteItem `json:"items"`
	QuantitiesB64 string      `json:"quantities_ct_b64"`
}

type BatchQuoteResult struct {
	Count    int    `json:"count"`
	BillsB64 string `json:"bills_ct_b64"`
}

type Product struct {
	ID    string  `json:"id"`
	NumID int     `json:"num_id"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
}

type Discount struct {
	Code     string  `json:"code"`
	NumID    int     `json:"num_id"`
	Rate     float64 `json:"rate"`
	FixedCut float64 `json:"fixed_cut"`
}

type Catalog struct {
	Products  []Product  `json:"products"`
	Discounts []Discount `json:"discounts"`
}

type Transaction struct {
	ID          string `json:"transaction_id"`
	MetadataB64 string `json:"metadata_ct_b64"`
	BillB64     string `json:"bill_ct_b64"`
}

type Client struct {
	baseURL string
	http    *http.Client
}
