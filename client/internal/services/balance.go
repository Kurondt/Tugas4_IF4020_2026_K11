package services

import (
	"context"
	"errors"
	"math"

	"tugas4-ckks-store/client/internal/remote"
	"tugas4-ckks-store/client/internal/storage"
)

func ciphertextPreview(ciphertext string) string {
	if len(ciphertext) > 36 {
		return ciphertext[:36] + "…"
	}
	return ciphertext
}

func (c *Service) decryptAmount(saved storage.Account, ciphertext string) (Amount, error) {
	value, err := c.crypto.DecryptScalar(saved.Keys.ParamsB64, saved.Keys.SecretB64, ciphertext)
	if err == nil && (math.IsNaN(value) || math.IsInf(value, 0)) {
		err = errors.New("decrypted amount is not finite")
	}
	return Amount{Value: value, Preview: ciphertextPreview(ciphertext)}, err
}

func (c *Service) readBalance(ctx context.Context, saved storage.Account) (remote.Balance, Amount, *Problem) {
	result, upstreamProblem := c.upstream.Balance(ctx, saved.UserID)
	if problem := fromRemote(upstreamProblem); problem != nil {
		return remote.Balance{}, Amount{}, problem
	}
	balance, err := c.decryptAmount(saved, result.BalanceB64)
	if err != nil || result.UserID != saved.UserID {
		return remote.Balance{}, Amount{}, fail(StoreFailure, "The client could not read the encrypted balance for this account.")
	}
	return result, balance, nil
}

func (c *Service) Balance(ctx context.Context, userID string) (AccountBalance, *Problem) {
	unlock := c.accounts.Lock(userID)
	defer unlock()
	saved, problem := c.account(userID)
	if problem != nil {
		return AccountBalance{}, problem
	}
	response, balance, problem := c.readBalance(ctx, saved)
	if problem != nil {
		return AccountBalance{}, problem
	}
	if saved.PendingActivation {
		// The saved zero ciphertext identifies our own activation after a lost response.
		if response.BalanceB64 != saved.InitialBalance {
			return AccountBalance{}, fail(Conflict, "The store’s balance does not match this pending activation. Check the account’s saved keys.")
		}
		saved.MarkActivated()
		if err := c.accounts.Save(saved); err != nil {
			return AccountBalance{}, fail(Internal, "The client could not update the saved account.")
		}
	}
	return AccountBalance{Account: AccountInfo(saved.AccountInfo), Balance: balance}, nil
}

func (c *Service) Topup(ctx context.Context, userID string, topup float64) (TopupResult, *Problem) {
	unlock := c.accounts.Lock(userID)
	defer unlock()
	saved, problem := c.account(userID)
	if problem != nil {
		return TopupResult{}, problem
	}
	if saved.PendingActivation {
		return TopupResult{}, fail(Conflict, "Check or finish this account’s activation first.")
	}
	if !positive(topup) {
		return TopupResult{}, fail(InvalidInput, "Enter a top-up amount greater than zero.")
	}
	limits, problem := c.limits(saved)
	if problem != nil {
		return TopupResult{}, problem
	}
	if limits.rejects(topup) {
		return TopupResult{}, limits.problem()
	}
	_, before, problem := c.readBalance(ctx, saved)
	if problem != nil {
		return TopupResult{}, problem
	}
	expected := before.Value + topup
	if limits.rejects(before.Value, expected) {
		return TopupResult{}, limits.problem()
	}
	amount, err := c.crypto.EncryptScalar(saved.Keys.ParamsB64, saved.Keys.PublicB64, topup)
	if err != nil {
		return TopupResult{}, fail(Internal, "The client could not encrypt the top-up amount.")
	}
	response, upstreamProblem := c.upstream.Topup(ctx, remote.TopupRequest{UserID: saved.UserID, AmountB64: amount})
	if problem := fromRemote(upstreamProblem); problem != nil {
		return TopupResult{}, problem
	}
	balance, err := c.decryptAmount(saved, response.BalanceB64)
	if err != nil || response.UserID != saved.UserID || !amountMatches(balance.Value, expected) {
		return TopupResult{}, unreadableWrite()
	}
	return TopupResult{Balance: balance}, nil
}
