package crypto

import (
	"math"
	"testing"
)

func TestBonus_SIMDBatchEvaluation(t *testing.T) {
	pf := loadTestProfiles(t)
	cc := NewClientCrypto()
	se := NewServerEvaluator()

	// 8 items with varied prices, quantities, and discount rules.
	allItems := []BatchItem{
		{Price: 12500, DiscountRate: 0.1, FixedCut: 500},  // COMBO10
		{Price: 25000, DiscountRate: 0.0, FixedCut: 0},    // NONE
		{Price: 18000, DiscountRate: 0.1, FixedCut: 0},    // DISC10
		{Price: 45000, DiscountRate: 0.0, FixedCut: 500},  // CUT500
		{Price: 12500, DiscountRate: 0.0, FixedCut: 0},    // NONE
		{Price: 25000, DiscountRate: 0.1, FixedCut: 500},  // COMBO10
		{Price: 18000, DiscountRate: 0.0, FixedCut: 500},  // CUT500
		{Price: 45000, DiscountRate: 0.1, FixedCut: 0},    // DISC10
	}
	allQtys := []float64{2, 1, 3, 1, 4, 2, 5, 2}

	for _, profName := range []string{"profile_a", "profile_b"} {
		t.Run(profName, func(t *testing.T) {
			kb, err := cc.GenerateKeys(pf.Profiles[profName])
			if err != nil {
				t.Fatalf("GenerateKeys: %v", err)
			}
			pub := PublicArtifacts{ParamsB64: kb.ParamsB64, PublicB64: kb.PublicB64, RelinB64: kb.RelinB64}
			zeroBalCT, _ := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 0.0)

			for _, batchSize := range []int{2, 8} {
				items := allItems[:batchSize]
				qtys := allQtys[:batchSize]

				qtyVecCT, err := cc.EncryptVector(kb.ParamsB64, kb.PublicB64, qtys)
				if err != nil {
					t.Fatalf("EncryptVector(%d): %v", batchSize, err)
				}

				batchRes, err := se.EvalBatchSIMD(pub, qtyVecCT, items)
				if err != nil {
					t.Fatalf("EvalBatchSIMD(%d): %v", batchSize, err)
				}
				if batchRes.Count != batchSize {
					t.Fatalf("got Count=%d, want %d", batchRes.Count, batchSize)
				}

				gotBills, err := cc.DecryptVector(kb.ParamsB64, kb.SecretB64, batchRes.BillsCTB64, batchSize)
				if err != nil {
					t.Fatalf("DecryptVector(%d): %v", batchSize, err)
				}

				// Compare each SIMD slot against both exact reference and single-item EvalTransact.
				for i, it := range items {
					wantExact := (it.Price * qtys[i] * (1.0 - it.DiscountRate)) - it.FixedCut

					singleQtyCT, _ := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, qtys[i])
					singleRes, err := se.EvalTransact(pub, zeroBalCT, singleQtyCT, it.Price, it.DiscountRate, it.FixedCut)
					if err != nil {
						t.Fatalf("single EvalTransact[%d]: %v", i, err)
					}
					singleBill, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, singleRes.BillCTB64)
					if err != nil {
						t.Fatalf("DecryptScalar single[%d]: %v", i, err)
					}

					if errExact := math.Abs(wantExact - gotBills[i]); errExact > 1e-1 {
						t.Errorf("batch(%d) slot %d vs exact: got=%.6f want=%.6f absErr=%.3e",
							batchSize, i, gotBills[i], wantExact, errExact)
					}
					if errSingle := math.Abs(singleBill - gotBills[i]); errSingle > 1e-1 {
						t.Errorf("batch(%d) slot %d vs single: simd=%.6f single=%.6f diff=%.3e",
							batchSize, i, gotBills[i], singleBill, errSingle)
					}
				}
				t.Logf("[%s] SIMD batch(%d) eval=%d ns, ct_b64_len=%d bytes",
					profName, batchSize, batchRes.EvalTimeNs, len(batchRes.BillsCTB64))
			}

			// Edge cases: empty items & exceeding MaxSlots.
			qtyVecCT, _ := cc.EncryptVector(kb.ParamsB64, kb.PublicB64, []float64{1})
			if _, err := se.EvalBatchSIMD(pub, qtyVecCT, nil); err == nil {
				t.Error("expected empty batch items to fail")
			}
			params, _ := decodeParams(kb.ParamsB64)
			tooMany := make([]BatchItem, params.MaxSlots()+1)
			if _, err := se.EvalBatchSIMD(pub, qtyVecCT, tooMany); err == nil {
				t.Error("expected batch exceeding MaxSlots to fail")
			}
		})
	}
}
