package api

import "tugas4-ckks-store/client/internal/services"

type activationInput struct {
	UserID  string `json:"user_id"`
	Profile string `json:"profile"`
}

type topupInput struct {
	Amount float64 `json:"amount"`
}

type batchQuoteInput struct {
	Items []services.OrderLine `json:"items"`
}

type errorResponse struct {
	Error     string `json:"error"`
	Uncertain bool   `json:"uncertain"`
}

type App struct {
	service     *services.Service
	serverURL   string
	accessToken string
}
