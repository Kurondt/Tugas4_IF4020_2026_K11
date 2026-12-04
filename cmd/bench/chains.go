package main

import (
	"fmt"
	"math/big"

	"tugas4-ckks-store/crypto"
)

type ChainOpKind string

const (
	OpTopup    ChainOpKind = "topup"
	OpTransact ChainOpKind = "transact"
)

type ChainOp struct {
	Kind         ChainOpKind
	Label        string
	Amount       float64
	AmountRat    *big.Rat
	Price        float64
	PriceRat     *big.Rat
	Qty          float64
	QtyRat       *big.Rat
	DiscountRate float64
	DiscountRat  *big.Rat
	FixedCut     float64
	FixedCutRat  *big.Rat
}

type ChainSpec struct {
	ID          string
	Description string
	Ops         []ChainOp
}

type AccuracyStepResult struct {
	Profile     string   `json:"profile"`
	ChainID     string   `json:"chain_id"`
	ChainOps    int      `json:"chain_ops"`
	Step        int      `json:"step"`
	OpType      string   `json:"op_type"`
	Description string   `json:"description"`
	ExactY      string   `json:"exact_y"`
	ExactYFloat float64  `json:"exact_y_float"`
	DecryptedY  float64  `json:"decrypted_y_hat"`
	AbsErr      float64  `json:"abs_err"`
	RelErr      *float64 `json:"rel_err,omitempty"`
	RelErrStr   string   `json:"rel_err_str"`
	BillExact   string   `json:"bill_exact,omitempty"`
	BillHat     *float64 `json:"bill_hat,omitempty"`
	BillAbsErr  *float64 `json:"bill_abs_err,omitempty"`
}

func rat(num, den int64) *big.Rat {
	return big.NewRat(num, den)
}

func topupOp(label string, amount float64, amountRat *big.Rat) ChainOp {
	return ChainOp{
		Kind:      OpTopup,
		Label:     label,
		Amount:    amount,
		AmountRat: amountRat,
	}
}

func txOp(label string, price float64, priceRat *big.Rat, qty float64, qtyRat *big.Rat, disc float64, discRat *big.Rat, cut float64, cutRat *big.Rat) ChainOp {
	return ChainOp{
		Kind:         OpTransact,
		Label:        label,
		Price:        price,
		PriceRat:     priceRat,
		Qty:          qty,
		QtyRat:       qtyRat,
		DiscountRate: disc,
		DiscountRat:  discRat,
		FixedCut:     cut,
		FixedCutRat:  cutRat,
	}
}

// defaultAccuracyChains returns 5 distinct sequential chains mixing topups,
// non-discounted purchases, and discounted purchases (including exact y=0 and negative balance).
func defaultAccuracyChains() []ChainSpec {
	return []ChainSpec{
		{
			ID:          "chain_1_standard",
			Description: "5 ops: topup + spec reference COMBO10 + NONE + topup + DISC10",
			Ops: []ChainOp{
				topupOp("topup_100k", 100000, rat(100000, 1)),
				txOp("PRD-001_COMBO10_q2", 12500, rat(12500, 1), 2, rat(2, 1), 0.1, rat(1, 10), 500, rat(500, 1)),
				txOp("PRD-002_NONE_q1", 25000, rat(25000, 1), 1, rat(1, 1), 0.0, rat(0, 1), 0, rat(0, 1)),
				topupOp("topup_50k", 50000, rat(50000, 1)),
				txOp("PRD-003_DISC10_q3", 18000, rat(18000, 1), 3, rat(3, 1), 0.1, rat(1, 10), 0, rat(0, 1)),
			},
		},
		{
			ID:          "chain_2_decimals",
			Description: "6 ops: fractional topups and fractional quantities with discounts",
			Ops: []ChainOp{
				topupOp("topup_12345.67", 12345.67, rat(1234567, 100)),
				topupOp("topup_7654.33", 7654.33, rat(765433, 100)),
				txOp("PRD-004_CUT500_q0.5", 45000, rat(45000, 1), 0.5, rat(1, 2), 0.0, rat(0, 1), 500, rat(500, 1)),
				txOp("PRD-001_NONE_q1", 12500, rat(12500, 1), 1, rat(1, 1), 0.0, rat(0, 1), 0, rat(0, 1)),
				topupOp("topup_5000.25", 5000.25, rat(20001, 4)),
				txOp("PRD-003_COMBO10_q2", 18000, rat(18000, 1), 2, rat(2, 1), 0.1, rat(1, 10), 500, rat(500, 1)),
			},
		},
		{
			ID:          "chain_3_zero_and_negative",
			Description: "5 ops: hits exact y=0 mid-chain (undefined rel err) and ends negative",
			Ops: []ChainOp{
				topupOp("topup_22k", 22000, rat(22000, 1)),
				txOp("PRD-001_COMBO10_q2_exact_zero", 12500, rat(12500, 1), 2, rat(2, 1), 0.1, rat(1, 10), 500, rat(500, 1)),
				topupOp("topup_30k", 30000, rat(30000, 1)),
				txOp("PRD-002_CUT500_q1", 25000, rat(25000, 1), 1, rat(1, 1), 0.0, rat(0, 1), 500, rat(500, 1)),
				txOp("PRD-003_NONE_q1_negative", 18000, rat(18000, 1), 1, rat(1, 1), 0.0, rat(0, 1), 0, rat(0, 1)),
			},
		},
		{
			ID:          "chain_4_interleaved_7ops",
			Description: "7 ops: repeated interleaved purchases (all discount modes) and topups",
			Ops: []ChainOp{
				topupOp("topup_250k", 250000, rat(250000, 1)),
				txOp("PRD-004_NONE_q2", 45000, rat(45000, 1), 2, rat(2, 1), 0.0, rat(0, 1), 0, rat(0, 1)),
				txOp("PRD-002_DISC10_q2", 25000, rat(25000, 1), 2, rat(2, 1), 0.1, rat(1, 10), 0, rat(0, 1)),
				txOp("PRD-003_CUT500_q3", 18000, rat(18000, 1), 3, rat(3, 1), 0.0, rat(0, 1), 500, rat(500, 1)),
				txOp("PRD-001_COMBO10_q4", 12500, rat(12500, 1), 4, rat(4, 1), 0.1, rat(1, 10), 500, rat(500, 1)),
				topupOp("topup_100k", 100000, rat(100000, 1)),
				txOp("PRD-004_COMBO10_q2", 45000, rat(45000, 1), 2, rat(2, 1), 0.1, rat(1, 10), 500, rat(500, 1)),
			},
		},
		{
			ID:          "chain_5_long_8ops",
			Description: "8 ops: large and small topups with 5 varied transactions",
			Ops: []ChainOp{
				topupOp("topup_1M", 1000000, rat(1000000, 1)),
				topupOp("topup_0.50", 0.50, rat(1, 2)),
				txOp("PRD-004_NONE_q5", 45000, rat(45000, 1), 5, rat(5, 1), 0.0, rat(0, 1), 0, rat(0, 1)),
				txOp("PRD-002_DISC10_q4", 25000, rat(25000, 1), 4, rat(4, 1), 0.1, rat(1, 10), 0, rat(0, 1)),
				txOp("PRD-003_CUT500_q6", 18000, rat(18000, 1), 6, rat(6, 1), 0.0, rat(0, 1), 500, rat(500, 1)),
				txOp("PRD-001_COMBO10_q10", 12500, rat(12500, 1), 10, rat(10, 1), 0.1, rat(1, 10), 500, rat(500, 1)),
				txOp("PRD-002_NONE_q3", 25000, rat(25000, 1), 3, rat(3, 1), 0.0, rat(0, 1), 0, rat(0, 1)),
				topupOp("topup_25000.75", 25000.75, rat(100003, 4)),
			},
		},
	}
}

func runAccuracyChains(profileName string, kb crypto.KeyBundle, cc crypto.ClientCrypto, se crypto.ServerEvaluator) ([]AccuracyStepResult, error) {
	pub := crypto.PublicArtifacts{
		ParamsB64: kb.ParamsB64,
		PublicB64: kb.PublicB64,
		RelinB64:  kb.RelinB64,
	}
	chains := defaultAccuracyChains()
	var results []AccuracyStepResult

	for _, ch := range chains {
		balCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 0.0)
		if err != nil {
			return nil, fmt.Errorf("%s/%s init encrypt: %w", profileName, ch.ID, err)
		}
		exactBal := big.NewRat(0, 1)

		// Record initial activation balance (y = 0) at step 0.
		initDec, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, balCT)
		if err != nil {
			return nil, fmt.Errorf("%s/%s init decrypt: %w", profileName, ch.ID, err)
		}
		absErr0, relPtr0, relStr0 := computeErrors(exactBal, initDec)
		exactF0, _ := exactBal.Float64()
		results = append(results, AccuracyStepResult{
			Profile:     profileName,
			ChainID:     ch.ID,
			ChainOps:    len(ch.Ops),
			Step:        0,
			OpType:      "activate",
			Description: "initial_zero_balance",
			ExactY:      exactBal.FloatString(6),
			ExactYFloat: exactF0,
			DecryptedY:  initDec,
			AbsErr:      absErr0,
			RelErr:      relPtr0,
			RelErrStr:   relStr0,
		})

		for i, op := range ch.Ops {
			stepNum := i + 1
			switch op.Kind {
			case OpTopup:
				topCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, op.Amount)
				if err != nil {
					return nil, fmt.Errorf("%s/%s step %d encrypt topup: %w", profileName, ch.ID, stepNum, err)
				}
				res, err := se.EvalTopup(pub, balCT, topCT)
				if err != nil {
					return nil, fmt.Errorf("%s/%s step %d eval topup: %w", profileName, ch.ID, stepNum, err)
				}
				balCT = res.BalanceCTB64
				exactBal = new(big.Rat).Add(exactBal, op.AmountRat)

				decBal, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, balCT)
				if err != nil {
					return nil, fmt.Errorf("%s/%s step %d decrypt: %w", profileName, ch.ID, stepNum, err)
				}
				absErr, relPtr, relStr := computeErrors(exactBal, decBal)
				exactF, _ := exactBal.Float64()
				results = append(results, AccuracyStepResult{
					Profile:     profileName,
					ChainID:     ch.ID,
					ChainOps:    len(ch.Ops),
					Step:        stepNum,
					OpType:      string(op.Kind),
					Description: op.Label,
					ExactY:      exactBal.FloatString(6),
					ExactYFloat: exactF,
					DecryptedY:  decBal,
					AbsErr:      absErr,
					RelErr:      relPtr,
					RelErrStr:   relStr,
				})

			case OpTransact:
				qtyCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, op.Qty)
				if err != nil {
					return nil, fmt.Errorf("%s/%s step %d encrypt qty: %w", profileName, ch.ID, stepNum, err)
				}
				res, err := se.EvalTransact(pub, balCT, qtyCT, op.Price, op.DiscountRate, op.FixedCut)
				if err != nil {
					return nil, fmt.Errorf("%s/%s step %d eval transact: %w", profileName, ch.ID, stepNum, err)
				}
				balCT = res.BalanceCTB64

				// Exact bill = (p * q * (1 - d)) - k
				oneMinusD := new(big.Rat).Sub(big.NewRat(1, 1), op.DiscountRat)
				exactBill := new(big.Rat).Mul(op.PriceRat, op.QtyRat)
				exactBill.Mul(exactBill, oneMinusD)
				exactBill.Sub(exactBill, op.FixedCutRat)
				exactBal = new(big.Rat).Sub(exactBal, exactBill)

				decBill, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, res.BillCTB64)
				if err != nil {
					return nil, fmt.Errorf("%s/%s step %d decrypt bill: %w", profileName, ch.ID, stepNum, err)
				}
				decBal, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, balCT)
				if err != nil {
					return nil, fmt.Errorf("%s/%s step %d decrypt bal: %w", profileName, ch.ID, stepNum, err)
				}

				billAbsErr, _, _ := computeErrors(exactBill, decBill)
				absErr, relPtr, relStr := computeErrors(exactBal, decBal)
				exactF, _ := exactBal.Float64()

				results = append(results, AccuracyStepResult{
					Profile:     profileName,
					ChainID:     ch.ID,
					ChainOps:    len(ch.Ops),
					Step:        stepNum,
					OpType:      string(op.Kind),
					Description: op.Label,
					ExactY:      exactBal.FloatString(6),
					ExactYFloat: exactF,
					DecryptedY:  decBal,
					AbsErr:      absErr,
					RelErr:      relPtr,
					RelErrStr:   relStr,
					BillExact:   exactBill.FloatString(6),
					BillHat:     &decBill,
					BillAbsErr:  &billAbsErr,
				})
			}
		}
	}

	return results, nil
}
