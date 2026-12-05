package services

import (
	"fmt"
	"math"

	"tugas4-ckks-store/client/internal/remote"
	"tugas4-ckks-store/client/internal/storage"
	"tugas4-ckks-store/crypto"
)

const amountTolerance = 0.01

func amountMatches(got, expected float64) bool {
	return math.Abs(got-expected) <= amountTolerance
}

func (c *Service) limits(saved storage.Account) (amountLimits, *Problem) {
	profile, err := c.profiles.ProfileByName(saved.Profile)
	if err != nil {
		return amountLimits{}, fail(Internal, "The client could not find this account’s CKKS limits.")
	}
	params, err := crypto.BuildCKKSParameters(profile)
	if err != nil || params.MaxDepth() < 2 {
		return amountLimits{}, fail(Internal, "This account’s CKKS profile cannot safely evaluate a purchase.")
	}
	billLevel := params.MaxLevel() - 2*params.LevelsConsumedPerRescaling()
	// The packed coefficients are bounded by the slot magnitudes averaged over
	// capacity. Use the bill's lowest modulus with headroom for rescaling and noise.
	packed := math.Exp2(float64(params.LogQLvl(billLevel)-params.LogDefaultScale()-5)) * float64(params.MaxSlots())
	scalar := profile.ClientMaxAbs
	if scalar == 0 {
		scalar = 500000
	}
	if scalar < 0 {
		return amountLimits{}, fail(Internal, "The client’s CKKS limits are invalid.")
	}
	return amountLimits{scalar: math.Min(scalar, packed), packed: packed}, nil
}

func (limits amountLimits) rejects(values ...float64) bool {
	for _, value := range values {
		if !(math.Abs(value) <= limits.scalar+amountTolerance) {
			return true
		}
	}
	return false
}

func (limits amountLimits) problem() *Problem {
	return fail(InvalidInput, fmt.Sprintf(
		"This account’s CKKS profile supports a maximum magnitude of %.2f for amounts, bill calculations, and balances.", limits.scalar,
	))
}

func expectedBill(line OrderLine, item remote.Product, rule remote.Discount) (subtotal, bill float64) {
	subtotal = item.Price * line.Quantity
	return subtotal, subtotal*(1-rule.Rate) - rule.FixedCut
}
