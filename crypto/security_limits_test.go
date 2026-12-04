package crypto

import (
	"encoding/base64"
	"fmt"
	"math"
	"path/filepath"
	"sync"
	"testing"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

// TestU07_MultiplicativeDepthExhaustion multiplies ciphertexts consecutively without
// bootstrapping until Lattigo rejects rescaling or the error exceeds tolerance.
func TestU07_MultiplicativeDepthExhaustion(t *testing.T) {
	pf := loadTestProfiles(t)

	for _, name := range []string{"profile_a", "profile_b"} {
		t.Run(name, func(t *testing.T) {
			params, err := BuildCKKSParameters(pf.Profiles[name])
			if err != nil {
				t.Fatalf("BuildCKKSParameters: %v", err)
			}

			kgen := rlwe.NewKeyGenerator(params)
			sk, pk := kgen.GenKeyPairNew()
			rlk := kgen.GenRelinearizationKeyNew(sk)

			encoder := ckks.NewEncoder(params)
			encryptor := rlwe.NewEncryptor(params, pk)
			decryptor := rlwe.NewDecryptor(params, sk)
			eval := ckks.NewEvaluator(params, rlwe.NewMemEvaluationKeySet(rlk))

			const baseVal = 1.5
			pt := ckks.NewPlaintext(params, params.MaxLevel())
			if err := encoder.Encode([]float64{baseVal}, pt); err != nil {
				t.Fatalf("Encode: %v", err)
			}
			ct, err := encryptor.EncryptNew(pt)
			if err != nil {
				t.Fatalf("EncryptNew: %v", err)
			}

			expected := baseVal
			exhausted := false

			// Try up to MaxLevel+2 consecutive multiplications.
			for step := 1; step <= params.MaxLevel()+2; step++ {
				factorCT, err := encryptor.EncryptNew(pt)
				if err != nil {
					t.Fatalf("EncryptNew factor: %v", err)
				}
				alignLevels(eval, ct, factorCT)

				prod, err := eval.MulRelinNew(ct, factorCT)
				if err != nil {
					t.Logf("[%s] step %d: MulRelin rejected at level=%d: %v", name, step, ct.Level(), err)
					exhausted = true
					break
				}
				if err := eval.Rescale(prod, prod); err != nil {
					t.Logf("[%s] step %d: Rescale rejected at level=%d (scale=%.3e): %v",
						name, step, prod.Level(), prod.Scale.Float64(), err)
					exhausted = true
					break
				}

				ct = prod
				expected *= baseVal

				dec := make([]float64, params.MaxSlots())
				if err := encoder.Decode(decryptor.DecryptNew(ct), dec); err != nil {
					t.Logf("[%s] step %d: Decode error: %v", name, step, err)
					exhausted = true
					break
				}
				absErr := math.Abs(expected - dec[0])
				t.Logf("[%s] step %d: level=%d scale=%.3e got=%.8f want=%.8f absErr=%.3e",
					name, step, ct.Level(), ct.Scale.Float64(), dec[0], expected, absErr)
				if absErr > 1e-1 {
					exhausted = true
					break
				}
			}

			if !exhausted {
				t.Fatalf("[%s] expected multiplicative depth exhaustion without bootstrapping", name)
			}
		})
	}
}

// TestU08_InvalidPayloadsAndCiphertextTampering verifies both:
// (A) malformed Base64 / binary / cross-context payloads are rejected, and
// (B) flipping a byte inside a structurally valid ciphertext is NOT detected by format validation
// (demonstrating CKKS provides confidentiality, not integrity/authentication).
func TestU08_InvalidPayloadsAndCiphertextTampering(t *testing.T) {
	pf := loadTestProfiles(t)
	cc := NewClientCrypto()
	se := NewServerEvaluator()

	kbA, err := cc.GenerateKeys(pf.Profiles["profile_a"])
	if err != nil {
		t.Fatalf("GenerateKeys profile_a: %v", err)
	}
	kbB, err := cc.GenerateKeys(pf.Profiles["profile_b"])
	if err != nil {
		t.Fatalf("GenerateKeys profile_b: %v", err)
	}
	pubA := PublicArtifacts{ParamsB64: kbA.ParamsB64, PublicB64: kbA.PublicB64, RelinB64: kbA.RelinB64}

	validCT, err := cc.EncryptScalar(kbA.ParamsB64, kbA.PublicB64, 50000.0)
	if err != nil {
		t.Fatalf("EncryptScalar: %v", err)
	}
	ctProfileB, err := cc.EncryptScalar(kbB.ParamsB64, kbB.PublicB64, 50000.0)
	if err != nil {
		t.Fatalf("EncryptScalar profile_b: %v", err)
	}

	// Part A: Malformed / mismatched inputs must fail validation & evaluation.
	if err := se.ValidateArtifacts(PublicArtifacts{}); err == nil {
		t.Error("expected empty artifacts to fail")
	}
	if err := se.ValidateArtifacts(PublicArtifacts{ParamsB64: kbA.ParamsB64, PublicB64: kbB.PublicB64, RelinB64: kbA.RelinB64}); err == nil {
		t.Error("expected cross-profile public key to fail ValidateArtifacts")
	}
	if err := se.ValidateCiphertext(kbA.ParamsB64, "!!!not-base64!!!"); err == nil {
		t.Error("expected invalid base64 to fail ValidateCiphertext")
	}
	if err := se.ValidateCiphertext(kbA.ParamsB64, base64.StdEncoding.EncodeToString([]byte("garbage-binary"))); err == nil {
		t.Error("expected corrupted binary to fail ValidateCiphertext")
	}
	if err := se.ValidateCiphertext(kbA.ParamsB64, ctProfileB); err == nil {
		t.Error("expected cross-profile ciphertext to fail ValidateCiphertext")
	}
	if _, err := se.EvalTopup(pubA, validCT, "!!!bad!!!"); err == nil {
		t.Error("expected EvalTopup with invalid ciphertext to fail")
	}
	if _, err := se.EvalTransact(pubA, validCT, ctProfileB, 12500, 0.1, 500); err == nil {
		t.Error("expected EvalTransact with cross-profile quantity ciphertext to fail")
	}

	// Part B: Byte tampering inside polynomial coefficient payload (still valid binary format).
	rawCT, err := base64.StdEncoding.DecodeString(validCT)
	if err != nil {
		t.Fatalf("decode validCT: %v", err)
	}
	tampered := make([]byte, len(rawCT))
	copy(tampered, rawCT)
	// Flip a byte near the middle of the polynomial coefficients (well past header metadata).
	tampered[len(tampered)/2] ^= 0xFF
	tamperedB64 := base64.StdEncoding.EncodeToString(tampered)

	formatErr := se.ValidateCiphertext(kbA.ParamsB64, tamperedB64)
	decTampered, decErr := cc.DecryptScalar(kbA.ParamsB64, kbA.SecretB64, tamperedB64)
	t.Logf("U08 tampered ciphertext: ValidateCiphertext err=%v, DecryptScalar=%.6f (err=%v, original=50000)",
		formatErr, decTampered, decErr)
	if formatErr != nil {
		t.Logf("U08 note: tampered byte rejected at unmarshal: %v", formatErr)
	} else if decErr == nil && math.Abs(decTampered-50000.0) < 1.0 {
		t.Fatalf("expected tampered ciphertext to corrupt decrypted value, still got %.6f", decTampered)
	}
}

// TestU09_MismatchedRelinearizationKey evaluates a transaction using Bob's relinearization key
// on Alice's ciphertexts and verifies that decryption does not match the reference value.
func TestU09_MismatchedRelinearizationKey(t *testing.T) {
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

	// Construct artifacts with Alice's params & pk, but Bob's relinearization key.
	mismatchedPub := PublicArtifacts{
		ParamsB64: alice.ParamsB64,
		PublicB64: alice.PublicB64,
		RelinB64:  bob.RelinB64,
	}

	balCT, _ := cc.EncryptScalar(alice.ParamsB64, alice.PublicB64, 100000.0)
	qtyCT, _ := cc.EncryptScalar(alice.ParamsB64, alice.PublicB64, 2.0)

	// Reference bill = 22000, reference balance = 78000.
	res, evalErr := se.EvalTransact(mismatchedPub, balCT, qtyCT, 12500.0, 0.1, 500.0)
	if evalErr != nil {
		t.Logf("U09 EvalTransact rejected mismatched rlk: %v", evalErr)
		return
	}

	gotBill, billErr := cc.DecryptScalar(alice.ParamsB64, alice.SecretB64, res.BillCTB64)
	gotBal, balErr := cc.DecryptScalar(alice.ParamsB64, alice.SecretB64, res.BalanceCTB64)
	t.Logf("U09 mismatched rlk: decrypted bill=%.6f (err=%v, want 22000), balance=%.6f (err=%v, want 78000)",
		gotBill, billErr, gotBal, balErr)

	if billErr == nil && math.Abs(gotBill-22000.0) < 10.0 {
		t.Fatalf("U09 failed: mismatched rlk still produced accurate bill %.6f", gotBill)
	}
}

func TestValidationEdgeCasesScaleAndDegree(t *testing.T) {
	pf := loadTestProfiles(t)
	if _, err := pf.ProfileByName(""); err != nil {
		t.Fatalf("ProfileByName empty (default) failed: %v", err)
	}
	if _, err := pf.ProfileByName("nonexistent"); err == nil {
		t.Fatal("expected unknown profile name to fail")
	}

	cc := NewClientCrypto()
	se := NewServerEvaluator()

	for _, name := range []string{"profile_a", "profile_b"} {
		t.Run(name, func(t *testing.T) {
			kb, err := cc.GenerateKeys(pf.Profiles[name])
			if err != nil {
				t.Fatalf("GenerateKeys: %v", err)
			}
			pub := PublicArtifacts{ParamsB64: kb.ParamsB64, PublicB64: kb.PublicB64, RelinB64: kb.RelinB64}
			params, err := decodeParams(kb.ParamsB64)
			if err != nil {
				t.Fatalf("decodeParams: %v", err)
			}

			// Verify EvalTransact restores exact DefaultScale on both billCT and updated balanceCT.
			balCTB64, _ := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 100000.0)
			qtyCTB64, _ := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 2.0)
			txRes, err := se.EvalTransact(pub, balCTB64, qtyCTB64, 12500.0, 0.1, 500.0)
			if err != nil {
				t.Fatalf("EvalTransact: %v", err)
			}
			billCT, err := decodeCiphertext(params, txRes.BillCTB64)
			if err != nil {
				t.Fatalf("decode billCT: %v", err)
			}
			newBalCT, err := decodeCiphertext(params, txRes.BalanceCTB64)
			if err != nil {
				t.Fatalf("decode newBalCT: %v", err)
			}
			if billCT.Scale.Cmp(params.DefaultScale()) != 0 {
				t.Errorf("billCT scale %v != DefaultScale %v", billCT.Scale.Float64(), params.DefaultScale().Float64())
			}
			if newBalCT.Scale.Cmp(params.DefaultScale()) != 0 {
				t.Errorf("newBalCT scale %v != DefaultScale %v", newBalCT.Scale.Float64(), params.DefaultScale().Float64())
			}

			// Truncated binary ciphertext must fail cleanly.
			rawCT, _ := base64.StdEncoding.DecodeString(balCTB64)
			truncB64 := base64.StdEncoding.EncodeToString(rawCT[:len(rawCT)/4])
			if err := se.ValidateCiphertext(kb.ParamsB64, truncB64); err == nil {
				t.Error("expected truncated ciphertext binary to fail ValidateCiphertext")
			}

			// Unrelinearized degree-2 ciphertext must be rejected by ValidateCiphertext / EvalTopup.
			ctObj, _ := decodeCiphertext(params, balCTB64)
			rlk, _ := decodeRelinKey(params, kb.RelinB64)
			eval := ckks.NewEvaluator(params, rlwe.NewMemEvaluationKeySet(rlk))
			deg2CT, err := eval.MulNew(ctObj, ctObj)
			if err != nil {
				t.Fatalf("MulNew: %v", err)
			}
			deg2B64, err := marshalToB64(deg2CT)
			if err != nil {
				t.Fatalf("marshal deg2: %v", err)
			}
			if err := se.ValidateCiphertext(kb.ParamsB64, deg2B64); err == nil {
				t.Error("expected degree-2 ciphertext to fail ValidateCiphertext")
			}
			if _, err := se.EvalTopup(pub, balCTB64, deg2B64); err == nil {
				t.Error("expected degree-2 ciphertext to fail EvalTopup")
			}

			// Mismatched ciphertext scales must be rejected cleanly by EvalTopup.
			rescaledDeg2, err := eval.RelinearizeNew(deg2CT)
			if err != nil {
				t.Fatalf("RelinearizeNew: %v", err)
			}
			// Do NOT rescale: rescaledDeg2 has scale = DefaultScale^2 != DefaultScale.
			wrongScaleB64, err := marshalToB64(rescaledDeg2)
			if err != nil {
				t.Fatalf("marshal wrongScale: %v", err)
			}
			if _, err := se.EvalTopup(pub, balCTB64, wrongScaleB64); err == nil {
				t.Error("expected EvalTopup with mismatched scale to fail")
			}

			// Verify config/catalog.json also parses cleanly if present.
			if _, err := LoadProfiles(filepath.Join("..", "config", "ckks_profiles.json")); err != nil {
				t.Errorf("LoadProfiles: %v", err)
			}
		})
	}
}

func TestConcurrentClientAndServerEvaluation(t *testing.T) {
	pf := loadTestProfiles(t)
	cc := NewClientCrypto()
	se := NewServerEvaluator()

	kb, err := cc.GenerateKeys(pf.Profiles["profile_a"])
	if err != nil {
		t.Fatalf("GenerateKeys: %v", err)
	}
	pub := PublicArtifacts{ParamsB64: kb.ParamsB64, PublicB64: kb.PublicB64, RelinB64: kb.RelinB64}

	const workers = 6
	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			balCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 100000.0)
			if err != nil {
				errs <- err
				return
			}
			topCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 5000.0)
			if err != nil {
				errs <- err
				return
			}
			topRes, err := se.EvalTopup(pub, balCT, topCT)
			if err != nil {
				errs <- err
				return
			}
			qtyCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 2.0)
			if err != nil {
				errs <- err
				return
			}
			txRes, err := se.EvalTransact(pub, topRes.BalanceCTB64, qtyCT, 12500.0, 0.1, 500.0)
			if err != nil {
				errs <- err
				return
			}
			got, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, txRes.BalanceCTB64)
			if err != nil {
				errs <- err
				return
			}
			if math.Abs(got-83000.0) > 1e-1 {
				errs <- fmt.Errorf("concurrent worker got=%.6f, want 83000", got)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent worker error: %v", err)
		}
	}
}
