package api

import (
	"io"
	"net/http"

	"tugas4-ckks-store/client/internal/services"
)

func (c *App) handleProfiles(w http.ResponseWriter, _ *http.Request) {
	result, problem := c.service.Profiles()
	writeResult(w, http.StatusOK, result, problem)
}

func (c *App) handleCatalog(w http.ResponseWriter, r *http.Request) {
	result, problem := c.service.Catalog(r.Context())
	writeResult(w, http.StatusOK, result, problem)
}

func (c *App) handleAccounts(w http.ResponseWriter, _ *http.Request) {
	result, problem := c.service.Accounts()
	writeResult(w, http.StatusOK, result, problem)
}

func (c *App) handleActivate(w http.ResponseWriter, r *http.Request) {
	var input activationInput
	if !readInput(w, r, &input) {
		return
	}
	result, problem := c.service.Activate(r.Context(), input.UserID, input.Profile)
	writeResult(w, http.StatusCreated, result, problem)
}

func (c *App) handleImport(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, services.MaxBackupSize))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Choose a backup archive smaller than 16 MiB."})
		return
	}
	result, problem := c.service.ImportBackup(data)
	writeResult(w, http.StatusOK, result, problem)
}

func (c *App) handleExport(w http.ResponseWriter, r *http.Request) {
	data, problem := c.service.ExportBackup(r.PathValue("user_id"))
	if problem != nil {
		writeProblem(w, problem)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="ckks-account.zip"`)
	_, _ = w.Write(data)
}

func (c *App) handleBalance(w http.ResponseWriter, r *http.Request) {
	result, problem := c.service.Balance(r.Context(), r.PathValue("user_id"))
	writeResult(w, http.StatusOK, result, problem)
}

func (c *App) handleTopup(w http.ResponseWriter, r *http.Request) {
	var input topupInput
	if !readInput(w, r, &input) {
		return
	}
	result, problem := c.service.Topup(r.Context(), r.PathValue("user_id"), input.Amount)
	writeResult(w, http.StatusOK, result, problem)
}

func (c *App) handleTransact(w http.ResponseWriter, r *http.Request) {
	var input services.OrderLine
	if !readInput(w, r, &input) {
		return
	}
	result, problem := c.service.Purchase(r.Context(), r.PathValue("user_id"), input)
	writeResult(w, http.StatusOK, result, problem)
}

func (c *App) handleTransactions(w http.ResponseWriter, r *http.Request) {
	result, problem := c.service.History(r.Context(), r.PathValue("user_id"))
	writeResult(w, http.StatusOK, result, problem)
}

func (c *App) handleBatchQuote(w http.ResponseWriter, r *http.Request) {
	var input batchQuoteInput
	if !readInput(w, r, &input) {
		return
	}
	result, problem := c.service.BatchQuote(r.Context(), r.PathValue("user_id"), input.Items)
	writeResult(w, http.StatusOK, result, problem)
}
