package services

import (
	"context"
	"math"

	"tugas4-ckks-store/client/internal/remote"
)

func (c *Service) Purchase(ctx context.Context, userID string, input OrderLine) (Receipt, *Problem) {
	unlock := c.accounts.Lock(userID)
	defer unlock()
	saved, problem := c.account(userID)
	if problem != nil {
		return Receipt{}, problem
	}
	if saved.PendingActivation {
		return Receipt{}, fail(Conflict, "Check or finish this account’s activation first.")
	}
	if !positive(input.Quantity) {
		return Receipt{}, fail(InvalidInput, "Enter a quantity greater than zero.")
	}
	catalog, problem := c.Catalog(ctx)
	if problem != nil {
		return Receipt{}, problem
	}
	item, rule, ok := resolve(catalog, input)
	if !ok {
		return Receipt{}, fail(InvalidInput, "Choose a product and discount from the catalog.")
	}
	limits, problem := c.limits(saved)
	if problem != nil {
		return Receipt{}, problem
	}
	subtotal, expected := expectedBill(input, item, rule)
	if limits.rejects(input.Quantity, item.Price, rule.FixedCut, subtotal, expected) {
		return Receipt{}, limits.problem()
	}
	_, before, problem := c.readBalance(ctx, saved)
	if problem != nil {
		return Receipt{}, problem
	}
	expectedBalance := before.Value - expected
	if limits.rejects(before.Value, expectedBalance) {
		return Receipt{}, limits.problem()
	}
	quantity, err := c.crypto.EncryptScalar(saved.Keys.ParamsB64, saved.Keys.PublicB64, input.Quantity)
	if err != nil {
		return Receipt{}, fail(Internal, "The client could not encrypt the quantity.")
	}
	metadata, err := c.crypto.EncryptVector(saved.Keys.ParamsB64, saved.Keys.PublicB64, []float64{
		float64(item.NumID), input.Quantity, float64(rule.NumID),
	})
	if err != nil {
		return Receipt{}, fail(Internal, "The client could not encrypt the purchase details.")
	}
	request := remote.PurchaseRequest{
		UserID:       saved.UserID,
		ProductID:    item.ID,
		DiscountCode: rule.Code,
		QuantityB64:  quantity,
		MetadataB64:  metadata,
	}
	response, upstreamProblem := c.upstream.Purchase(ctx, request)
	if problem := fromRemote(upstreamProblem); problem != nil {
		return Receipt{}, problem
	}
	bill, billErr := c.decryptAmount(saved, response.BillB64)
	balance, balanceErr := c.decryptAmount(saved, response.BalanceB64)
	if response.ID == "" || billErr != nil || balanceErr != nil ||
		!amountMatches(bill.Value, expected) || !amountMatches(balance.Value, expectedBalance) {
		return Receipt{}, unreadableWrite()
	}
	return Receipt{ID: response.ID, Bill: bill, Balance: balance}, nil
}

func (c *Service) BatchQuote(ctx context.Context, userID string, lines []OrderLine) (Quote, *Problem) {
	saved, problem := c.account(userID)
	if problem != nil {
		return Quote{}, problem
	}
	if saved.PendingActivation {
		return Quote{}, fail(Conflict, "Check or finish this account’s activation first.")
	}
	if len(lines) == 0 || len(lines) > saved.Slots {
		return Quote{}, fail(InvalidInput, "Add at least one item and stay within the selected account’s slot capacity.")
	}
	catalog, problem := c.Catalog(ctx)
	if problem != nil {
		return Quote{}, problem
	}
	limits, problem := c.limits(saved)
	if problem != nil {
		return Quote{}, problem
	}
	items := make([]remote.QuoteItem, 0, len(lines))
	quantities := make([]float64, 0, len(lines))
	expected := make([]float64, 0, len(lines))
	var quantitiesSum, pricesSum, cutsSum, subtotalsSum, billsSum float64
	for _, line := range lines {
		item, rule, ok := resolve(catalog, line)
		if !ok || !positive(line.Quantity) {
			return Quote{}, fail(InvalidInput, "Choose a product, discount, and positive quantity for every item.")
		}
		subtotal, bill := expectedBill(line, item, rule)
		if limits.rejects(line.Quantity, item.Price, rule.FixedCut, subtotal, bill) {
			return Quote{}, limits.problem()
		}
		quantitiesSum += math.Abs(line.Quantity)
		pricesSum += math.Abs(item.Price)
		cutsSum += math.Abs(rule.FixedCut)
		subtotalsSum += math.Abs(subtotal)
		billsSum += math.Abs(bill)
		expected = append(expected, bill)
		items = append(items, remote.QuoteItem{ProductID: item.ID, DiscountCode: rule.Code})
		quantities = append(quantities, line.Quantity)
	}
	if max(quantitiesSum, pricesSum, cutsSum, subtotalsSum, billsSum) > limits.packed {
		return Quote{}, fail(InvalidInput, "These values are too large for one encrypted batch. Split them into smaller batches.")
	}
	packed, err := c.crypto.EncryptVector(saved.Keys.ParamsB64, saved.Keys.PublicB64, quantities)
	if err != nil {
		return Quote{}, fail(Internal, "The client could not encrypt the quantities.")
	}
	request := remote.BatchQuoteRequest{UserID: saved.UserID, Items: items, QuantitiesB64: packed}
	response, upstreamProblem := c.upstream.BatchQuote(ctx, request)
	if problem := fromRemote(upstreamProblem); problem != nil {
		return Quote{}, problem
	}
	if response.Count != len(items) {
		return Quote{}, fail(StoreFailure, "The store returned the wrong number of quotes.")
	}
	bills, err := c.crypto.DecryptVector(saved.Keys.ParamsB64, saved.Keys.SecretB64, response.BillsB64, len(items))
	if err != nil {
		return Quote{}, fail(StoreFailure, "The client could not read the encrypted quotes.")
	}
	for i, bill := range bills {
		if !amountMatches(bill, expected[i]) {
			return Quote{}, fail(StoreFailure, "The client could not read the encrypted quotes.")
		}
	}
	return Quote{Bills: bills, Preview: ciphertextPreview(response.BillsB64)}, nil
}
