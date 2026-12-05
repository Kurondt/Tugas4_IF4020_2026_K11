package services

import (
	"context"
	"fmt"
	"math"
	"time"

	"tugas4-ckks-store/client/internal/remote"
	"tugas4-ckks-store/client/internal/storage"
)

const metadataIDTolerance = 0.01

func recoverDetails(catalog remote.Catalog, values []float64) *TransactionDetails {
	if len(values) != 3 || !positive(values[1]) {
		return nil
	}
	var name, code string
	for _, item := range catalog.Products {
		if math.Abs(values[0]-float64(item.NumID)) <= metadataIDTolerance {
			name = item.Name
			break
		}
	}
	for _, discount := range catalog.Discounts {
		if math.Abs(values[2]-float64(discount.NumID)) <= metadataIDTolerance {
			code = discount.Code
			break
		}
	}
	if name == "" {
		name = recoveredID("Product", values[0])
	}
	if code == "" {
		code = recoveredID("Discount", values[2])
	}
	return &TransactionDetails{Product: name, Quantity: values[1], Discount: code}
}

func recoveredID(label string, value float64) string {
	rounded := math.Round(value)
	if math.Abs(rounded) <= float64(1<<53) && math.Abs(value-rounded) <= metadataIDTolerance {
		return fmt.Sprintf("%s #%.0f", label, rounded)
	}
	return label + " unavailable"
}

func (c *Service) transactionView(saved storage.Account, record remote.Transaction, catalog remote.Catalog) Transaction {
	view := Transaction{ID: record.ID, MetadataPreview: ciphertextPreview(record.MetadataB64)}
	if bill, err := c.decryptAmount(saved, record.BillB64); err == nil {
		view.Bill = &bill
	}
	metadata, err := c.crypto.DecryptVector(saved.Keys.ParamsB64, saved.Keys.SecretB64, record.MetadataB64, 3)
	if err == nil {
		view.Details = recoverDetails(catalog, metadata)
	}
	return view
}

func (c *Service) History(ctx context.Context, userID string) ([]Transaction, *Problem) {
	saved, problem := c.account(userID)
	if problem != nil {
		return nil, problem
	}
	catalogContext, cancel := context.WithTimeout(ctx, 2*time.Second)
	catalog, _ := c.Catalog(catalogContext)
	cancel()

	entries := make([]Transaction, 0)
	upstreamProblem := c.upstream.WalkTransactions(ctx, saved.UserID, func(record remote.Transaction) {
		entries = append(entries, c.transactionView(saved, record, catalog))
	})
	if problem := fromRemote(upstreamProblem); problem != nil {
		return nil, problem
	}
	return entries, nil
}
