package crypto

import (
	"encoding/base64"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"testing"
)

func loadTestProfiles(t *testing.T) ProfilesFile {
	t.Helper()
	pf, err := LoadProfiles(filepath.Join("..", "config", "ckks_profiles.json"))
	if err != nil {
		t.Fatalf("LoadProfiles failed: %v", err)
	}
	return pf
}

func ratFromFloat(v float64) *big.Rat {
	r := new(big.Rat).SetFloat64(v)
	if r == nil {
		panic("non-finite float")
	}
	return r
}

func ratFloat(r *big.Rat) float64 {
	f, _ := r.Float64()
	return f
}

func assertApprox(t *testing.T, label string, got float64, want *big.Rat, tol float64) {
	t.Helper()
	wantF := ratFloat(want)
	absErr := math.Abs(wantF - got)
	if absErr > tol {
		t.Errorf("%s: got=%.10f want=%.10f absErr=%.3e > tol=%.1e", label, got, wantF, absErr, tol)
	}
}

func TestU01_ActivationZeroBalance(t *testing.T) {
	pf := loadTestProfiles(t)
	cc := NewClientCrypto()
	se := NewServerEvaluator()

	for _, name := range []string{"profile_a", "profile_b"} {
		t.Run(name, func(t *testing.T) {
			kb, err := cc.GenerateKeys(pf.Profiles[name])
			if err != nil {
				t.Fatalf("GenerateKeys: %v", err)
			}
			pub := PublicArtifacts{ParamsB64: kb.ParamsB64, PublicB64: kb.PublicB64, RelinB64: kb.RelinB64}
			if err := se.ValidateArtifacts(pub); err != nil {
				t.Fatalf("ValidateArtifacts: %v", err)
			}

			zeroCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 0.0)
			if err != nil {
				t.Fatalf("EncryptScalar(0): %v", err)
			}
			if err := se.ValidateCiphertext(kb.ParamsB64, zeroCT); err != nil {
				t.Fatalf("ValidateCiphertext: %v", err)
			}

			got, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, zeroCT)
			if err != nil {
				t.Fatalf("DecryptScalar: %v", err)
			}
			t.Logf("[%s] U01 zero balance decrypted=%.10e (absErr=%.3e)", name, got, math.Abs(got))
			assertApprox(t, "U01 zero balance", got, big.NewRat(0, 1), 1e-4)
		})
	}
}

func TestU02_KeyAndCiphertextPersistence(t *testing.T) {
	pf := loadTestProfiles(t)
	cc1 := NewClientCrypto()
	se1 := NewServerEvaluator()

	kb, err := cc1.GenerateKeys(pf.Profiles["profile_a"])
	if err != nil {
		t.Fatalf("GenerateKeys: %v", err)
	}
	pub := PublicArtifacts{ParamsB64: kb.ParamsB64, PublicB64: kb.PublicB64, RelinB64: kb.RelinB64}

	// Simulate initial balance + topup + transaction before restart.
	balCT, err := cc1.EncryptScalar(kb.ParamsB64, kb.PublicB64, 0.0)
	if err != nil {
		t.Fatalf("EncryptScalar(0): %v", err)
	}
	topCT, err := cc1.EncryptScalar(kb.ParamsB64, kb.PublicB64, 100000.0)
	if err != nil {
		t.Fatalf("EncryptScalar(100000): %v", err)
	}
	topRes, err := se1.EvalTopup(pub, balCT, topCT)
	if err != nil {
		t.Fatalf("EvalTopup: %v", err)
	}

	// Persist raw binary key files and base64 ciphertext to disk (simulate client/server restart).
	dir := t.TempDir()
	writeB64AsBin := func(filename, b64 string) {
		t.Helper()
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			t.Fatalf("decode %s: %v", filename, err)
		}
		if err := os.WriteFile(filepath.Join(dir, filename), raw, 0600); err != nil {
			t.Fatalf("write %s: %v", filename, err)
		}
	}
	writeB64AsBin("params.bin", kb.ParamsB64)
	writeB64AsBin("secret.key", kb.SecretB64)
	writeB64AsBin("public.key", kb.PublicB64)
	writeB64AsBin("relin.key", kb.RelinB64)
	if err := os.WriteFile(filepath.Join(dir, "balance.ct.b64"), []byte(topRes.BalanceCTB64), 0600); err != nil {
		t.Fatalf("write balance: %v", err)
	}

	// Reload from disk into fresh instances.
	readBinAsB64 := func(filename string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, filename))
		if err != nil {
			t.Fatalf("read %s: %v", filename, err)
		}
		return base64.StdEncoding.EncodeToString(raw)
	}
	reloadedKB := KeyBundle{
		ParamsB64: readBinAsB64("params.bin"),
		SecretB64: readBinAsB64("secret.key"),
		PublicB64: readBinAsB64("public.key"),
		RelinB64:  readBinAsB64("relin.key"),
	}
	savedBalB64, err := os.ReadFile(filepath.Join(dir, "balance.ct.b64"))
	if err != nil {
		t.Fatalf("read balance: %v", err)
	}

	cc2 := NewClientCrypto()
	se2 := NewServerEvaluator()
	reloadedPub := PublicArtifacts{
		ParamsB64: reloadedKB.ParamsB64,
		PublicB64: reloadedKB.PublicB64,
		RelinB64:  reloadedKB.RelinB64,
	}

	gotBal, err := cc2.DecryptScalar(reloadedKB.ParamsB64, reloadedKB.SecretB64, string(savedBalB64))
	if err != nil {
		t.Fatalf("DecryptScalar after reload: %v", err)
	}
	assertApprox(t, "U02 reloaded balance", gotBal, big.NewRat(100000, 1), 1e-3)

	// Continue transacting after reload without regenerating keys.
	qtyCT, err := cc2.EncryptScalar(reloadedKB.ParamsB64, reloadedKB.PublicB64, 2.0)
	if err != nil {
		t.Fatalf("EncryptScalar(2): %v", err)
	}
	txRes, err := se2.EvalTransact(reloadedPub, string(savedBalB64), qtyCT, 12500.0, 0.1, 500.0)
	if err != nil {
		t.Fatalf("EvalTransact after reload: %v", err)
	}
	gotAfterTx, err := cc2.DecryptScalar(reloadedKB.ParamsB64, reloadedKB.SecretB64, txRes.BalanceCTB64)
	if err != nil {
		t.Fatalf("DecryptScalar after tx: %v", err)
	}
	assertApprox(t, "U02 balance after post-restart tx", gotAfterTx, big.NewRat(78000, 1), 1e-2)
}

func TestU03_MultiUserIsolation(t *testing.T) {
	pf := loadTestProfiles(t)
	cc := NewClientCrypto()
	se := NewServerEvaluator()

	alice, err := cc.GenerateKeys(pf.Profiles["profile_a"])
	if err != nil {
		t.Fatalf("GenerateKeys alice: %v", err)
	}
	bob, err := cc.GenerateKeys(pf.Profiles["profile_a"])
	if err != nil {
		t.Fatalf("GenerateKeys bob: %v", err)
	}

	alicePub := PublicArtifacts{ParamsB64: alice.ParamsB64, PublicB64: alice.PublicB64, RelinB64: alice.RelinB64}
	bobPub := PublicArtifacts{ParamsB64: bob.ParamsB64, PublicB64: bob.PublicB64, RelinB64: bob.RelinB64}

	aliceBal, _ := cc.EncryptScalar(alice.ParamsB64, alice.PublicB64, 100000.0)
	aliceQty, _ := cc.EncryptScalar(alice.ParamsB64, alice.PublicB64, 2.0)
	aliceTx, err := se.EvalTransact(alicePub, aliceBal, aliceQty, 12500.0, 0.1, 500.0)
	if err != nil {
		t.Fatalf("alice EvalTransact: %v", err)
	}

	bobBal, _ := cc.EncryptScalar(bob.ParamsB64, bob.PublicB64, 50000.0)
	bobTop, _ := cc.EncryptScalar(bob.ParamsB64, bob.PublicB64, 15000.0)
	bobRes, err := se.EvalTopup(bobPub, bobBal, bobTop)
	if err != nil {
		t.Fatalf("bob EvalTopup: %v", err)
	}

	// Each user decrypts their own ciphertext accurately.
	gotAlice, err := cc.DecryptScalar(alice.ParamsB64, alice.SecretB64, aliceTx.BalanceCTB64)
	if err != nil {
		t.Fatalf("alice decrypt own balance: %v", err)
	}
	assertApprox(t, "alice own balance", gotAlice, big.NewRat(78000, 1), 1e-2)

	gotBob, err := cc.DecryptScalar(bob.ParamsB64, bob.SecretB64, bobRes.BalanceCTB64)
	if err != nil {
		t.Fatalf("bob decrypt own balance: %v", err)
	}
	assertApprox(t, "bob own balance", gotBob, big.NewRat(65000, 1), 1e-2)

	// Bob tries to decrypt Alice's ciphertext -> must not recover 78000.
	bobOnAlice, err := cc.DecryptScalar(alice.ParamsB64, bob.SecretB64, aliceTx.BalanceCTB64)
	t.Logf("U03 Bob decrypting Alice's balance (want 78000): got=%.6f, err=%v", bobOnAlice, err)
	if err == nil && math.Abs(bobOnAlice-78000.0) < 100.0 {
		t.Fatalf("U03 failed: Bob recovered Alice's balance %.6f", bobOnAlice)
	}
}

func TestU04_RepeatedTopups(t *testing.T) {
	pf := loadTestProfiles(t)
	cc := NewClientCrypto()
	se := NewServerEvaluator()

	amounts := []struct {
		f float64
		r *big.Rat
	}{
		{100000.0, big.NewRat(100000, 1)},
		{2500.50, big.NewRat(5001, 2)},
		{1234.75, big.NewRat(4939, 4)},
		{0.25, big.NewRat(1, 4)},
		{50000.0, big.NewRat(50000, 1)},
	}

	for _, name := range []string{"profile_a", "profile_b"} {
		t.Run(name, func(t *testing.T) {
			kb, err := cc.GenerateKeys(pf.Profiles[name])
			if err != nil {
				t.Fatalf("GenerateKeys: %v", err)
			}
			pub := PublicArtifacts{ParamsB64: kb.ParamsB64, PublicB64: kb.PublicB64, RelinB64: kb.RelinB64}

			balCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 0.0)
			if err != nil {
				t.Fatalf("EncryptScalar(0): %v", err)
			}
			exact := big.NewRat(0, 1)

			for i, amt := range amounts {
				topCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, amt.f)
				if err != nil {
					t.Fatalf("EncryptScalar(%v): %v", amt.f, err)
				}
				res, err := se.EvalTopup(pub, balCT, topCT)
				if err != nil {
					t.Fatalf("EvalTopup[%d]: %v", i, err)
				}
				balCT = res.BalanceCTB64
				exact.Add(exact, amt.r)

				got, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, balCT)
				if err != nil {
					t.Fatalf("DecryptScalar[%d]: %v", i, err)
				}
				assertApprox(t, "U04 topup step", got, exact, 1e-2)
			}
		})
	}
}

func TestU05_TransactionsDiscountsAndMetadata(t *testing.T) {
	pf := loadTestProfiles(t)
	cc := NewClientCrypto()
	se := NewServerEvaluator()

	type txCase struct {
		name      string
		prodNumID float64
		discNumID float64
		price     float64
		qty       float64
		discRate  float64
		fixedCut  float64
		wantBill  *big.Rat
	}

	cases := []txCase{
		// Spec reference case: 12500 * 2 * (1 - 0.1) - 500 = 22000
		{"COMBO10_ref", 1, 3, 12500, 2, 0.1, 500, big.NewRat(22000, 1)},
		// No discount: 25000 * 1 * 1 - 0 = 25000
		{"NONE", 2, 0, 25000, 1, 0.0, 0, big.NewRat(25000, 1)},
		// Percentage discount: 18000 * 3 * 0.9 - 0 = 48600
		{"DISC10", 3, 1, 18000, 3, 0.1, 0, big.NewRat(48600, 1)},
		// Fixed cut only: 45000 * 1 * 1 - 500 = 44500
		{"CUT500", 4, 2, 45000, 1, 0.0, 500, big.NewRat(44500, 1)},
	}

	for _, name := range []string{"profile_a", "profile_b"} {
		t.Run(name, func(t *testing.T) {
			kb, err := cc.GenerateKeys(pf.Profiles[name])
			if err != nil {
				t.Fatalf("GenerateKeys: %v", err)
			}
			pub := PublicArtifacts{ParamsB64: kb.ParamsB64, PublicB64: kb.PublicB64, RelinB64: kb.RelinB64}

			balCT, _ := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 100000.0)
			exactBal := big.NewRat(100000, 1)

			// Interleave transactions and topups to prove balance level stays valid indefinitely.
			for i, tc := range cases {
				if i == 2 {
					// Topup in the middle (fresh ciphertext at MaxLevel added to balance at MaxLevel-2).
					topCT, _ := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 80000.0)
					topRes, err := se.EvalTopup(pub, balCT, topCT)
					if err != nil {
						t.Fatalf("mid-chain EvalTopup: %v", err)
					}
					balCT = topRes.BalanceCTB64
					exactBal.Add(exactBal, big.NewRat(80000, 1))
				}

				qtyCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, tc.qty)
				if err != nil {
					t.Fatalf("EncryptScalar qty: %v", err)
				}
				metaCT, err := cc.EncryptVector(kb.ParamsB64, kb.PublicB64, []float64{tc.prodNumID, tc.qty, tc.discNumID})
				if err != nil {
					t.Fatalf("EncryptVector meta: %v", err)
				}

				res, err := se.EvalTransact(pub, balCT, qtyCT, tc.price, tc.discRate, tc.fixedCut)
				if err != nil {
					t.Fatalf("EvalTransact(%s): %v", tc.name, err)
				}
				balCT = res.BalanceCTB64
				exactBal.Sub(exactBal, tc.wantBill)

				gotBill, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, res.BillCTB64)
				if err != nil {
					t.Fatalf("DecryptScalar bill: %v", err)
				}
				gotBal, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, balCT)
				if err != nil {
					t.Fatalf("DecryptScalar balance: %v", err)
				}
				assertApprox(t, tc.name+" bill", gotBill, tc.wantBill, 1e-1)
				assertApprox(t, tc.name+" balance", gotBal, exactBal, 1e-1)

				// Recover metadata IDs with rounding tolerance.
				gotMeta, err := cc.DecryptVector(kb.ParamsB64, kb.SecretB64, metaCT, 3)
				if err != nil {
					t.Fatalf("DecryptVector meta: %v", err)
				}
				if math.Round(gotMeta[0]) != tc.prodNumID || math.Abs(gotMeta[0]-tc.prodNumID) > 1e-2 {
					t.Errorf("%s meta prod_id: got %.6f want %v", tc.name, gotMeta[0], tc.prodNumID)
				}
				if math.Abs(gotMeta[1]-tc.qty) > 1e-2 {
					t.Errorf("%s meta qty: got %.6f want %v", tc.name, gotMeta[1], tc.qty)
				}
				if math.Round(gotMeta[2]) != tc.discNumID || math.Abs(gotMeta[2]-tc.discNumID) > 1e-2 {
					t.Errorf("%s meta disc_id: got %.6f want %v", tc.name, gotMeta[2], tc.discNumID)
				}
			}
		})
	}
}

func TestU06_InsufficientBalanceNegativeResult(t *testing.T) {
	pf := loadTestProfiles(t)
	cc := NewClientCrypto()
	se := NewServerEvaluator()

	kb, err := cc.GenerateKeys(pf.Profiles["profile_a"])
	if err != nil {
		t.Fatalf("GenerateKeys: %v", err)
	}
	pub := PublicArtifacts{ParamsB64: kb.ParamsB64, PublicB64: kb.PublicB64, RelinB64: kb.RelinB64}

	balCT, _ := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 10000.0)
	qtyCT, _ := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 2.0)

	// Bill = 22000 > balance 10000 -> balance should become -12000.
	res, err := se.EvalTransact(pub, balCT, qtyCT, 12500.0, 0.1, 500.0)
	if err != nil {
		t.Fatalf("EvalTransact: %v", err)
	}

	gotBal, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, res.BalanceCTB64)
	if err != nil {
		t.Fatalf("DecryptScalar: %v", err)
	}
	t.Logf("U06 negative balance decrypted=%.6f (want -12000)", gotBal)
	if gotBal >= 0 {
		t.Fatalf("expected negative balance, got %.6f", gotBal)
	}
	assertApprox(t, "U06 negative balance", gotBal, big.NewRat(-12000, 1), 1e-1)
}
