package crypto

import (
	"math"
	"path/filepath"
	"testing"
)

func TestLoadProfilesAndBuildParameters(t *testing.T) {
	pf, err := LoadProfiles(filepath.Join("..", "config", "ckks_profiles.json"))
	if err != nil {
		t.Fatalf("LoadProfiles failed: %v", err)
	}
	if pf.DefaultProfile != "profile_a" {
		t.Errorf("expected default_profile=profile_a, got %q", pf.DefaultProfile)
	}
	defProf, err := pf.ProfileByName("")
	if err != nil || defProf.Name != "profile_a" {
		t.Fatalf("ProfileByName(\"\") = %+v, err=%v", defProf, err)
	}
	if _, err := pf.ProfileByName("nonexistent"); err == nil {
		t.Error("expected unknown profile name to return error")
	}
	for _, name := range []string{"profile_a", "profile_b"} {
		prof, ok := pf.Profiles[name]
		if !ok {
			t.Fatalf("missing profile %q", name)
		}
		params, err := BuildCKKSParameters(prof)
		if err != nil {
			t.Fatalf("BuildCKKSParameters(%s) failed: %v", name, err)
		}
		if params.MaxLevel() < 2 {
			t.Errorf("profile %s max level = %d, want >= 2", name, params.MaxLevel())
		}
		t.Logf("%s: N=%d, MaxSlots=%d, MaxLevel=%d, LogQP=%.2f, LogDefaultScale=%d",
			name, params.N(), params.MaxSlots(), params.MaxLevel(), params.LogQP(), params.LogDefaultScale())
	}

	// Verify insecure profile is rejected by 128-bit RLWE security check.
	insecure := ProfileConfig{
		Name:            "insecure_test",
		LogN:            13,
		LogQ:            []int{60, 40, 40, 60},
		LogP:            []int{60},
		LogDefaultScale: 40,
		SecurityBits:    128,
	}
	if _, err := BuildCKKSParameters(insecure); err == nil {
		t.Fatal("expected insecure profile (logN=13, logQP=260) to be rejected, but it succeeded")
	}
}

func TestLattigoClientCryptoRoundTrip(t *testing.T) {
	pf, err := LoadProfiles(filepath.Join("..", "config", "ckks_profiles.json"))
	if err != nil {
		t.Fatalf("LoadProfiles failed: %v", err)
	}

	cc := NewLattigoClientCrypto()
	const tol = 1e-4

	for _, name := range []string{"profile_a", "profile_b"} {
		prof := pf.Profiles[name]
		t.Run(name, func(t *testing.T) {
			kb, err := cc.GenerateKeys(prof)
			if err != nil {
				t.Fatalf("GenerateKeys failed: %v", err)
			}

			// Verify all artifacts decode cleanly against params.
			params, err := decodeParams(kb.ParamsB64)
			if err != nil {
				t.Fatalf("decodeParams failed: %v", err)
			}
			if _, err := decodePublicKey(params, kb.PublicB64); err != nil {
				t.Fatalf("decodePublicKey failed: %v", err)
			}
			if _, err := decodeSecretKey(params, kb.SecretB64); err != nil {
				t.Fatalf("decodeSecretKey failed: %v", err)
			}
			if _, err := decodeRelinKey(params, kb.RelinB64); err != nil {
				t.Fatalf("decodeRelinKey failed: %v", err)
			}

			// Scalar round-trip (U01 zero + positive, decimal, negative).
			scalars := []float64{0.0, 100000.0, 12500.75, -500.25}
			for _, want := range scalars {
				ct, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, want)
				if err != nil {
					t.Fatalf("EncryptScalar(%v) failed: %v", want, err)
				}
				got, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, ct)
				if err != nil {
					t.Fatalf("DecryptScalar(%v) failed: %v", want, err)
				}
				if diff := math.Abs(got - want); diff > tol {
					t.Errorf("scalar mismatch for %v: got %.10f (abs err %.3e > %.1e)", want, got, diff, tol)
				}
			}

			// Vector round-trip (transaction metadata & SIMD batch).
			vec := []float64{1, 2, 3, 4.5, 10, 0, 25000, 99.95}
			vecCT, err := cc.EncryptVector(kb.ParamsB64, kb.PublicB64, vec)
			if err != nil {
				t.Fatalf("EncryptVector failed: %v", err)
			}
			gotVec, err := cc.DecryptVector(kb.ParamsB64, kb.SecretB64, vecCT, len(vec))
			if err != nil {
				t.Fatalf("DecryptVector failed: %v", err)
			}
			for i, want := range vec {
				if diff := math.Abs(gotVec[i] - want); diff > tol {
					t.Errorf("vec[%d] mismatch: want %v, got %.10f (abs err %.3e)", i, want, gotVec[i], diff)
				}
			}
		})
	}
}

func TestLattigoClientUserIsolationAndErrors(t *testing.T) {
	pf, err := LoadProfiles(filepath.Join("..", "config", "ckks_profiles.json"))
	if err != nil {
		t.Fatalf("LoadProfiles failed: %v", err)
	}
	cc := NewLattigoClientCrypto()

	alice, err := cc.GenerateKeys(pf.Profiles["profile_a"])
	if err != nil {
		t.Fatalf("GenerateKeys alice failed: %v", err)
	}
	bob, err := cc.GenerateKeys(pf.Profiles["profile_a"])
	if err != nil {
		t.Fatalf("GenerateKeys bob failed: %v", err)
	}
	charlie, err := cc.GenerateKeys(pf.Profiles["profile_b"])
	if err != nil {
		t.Fatalf("GenerateKeys charlie (profile_b) failed: %v", err)
	}

	// U03: Decrypting Alice's ciphertext with Bob's secret key must not recover the plaintext.
	const secretVal = 78000.0
	aliceCT, err := cc.EncryptScalar(alice.ParamsB64, alice.PublicB64, secretVal)
	if err != nil {
		t.Fatalf("EncryptScalar failed: %v", err)
	}
	wrongDec, err := cc.DecryptScalar(alice.ParamsB64, bob.SecretB64, aliceCT)
	if err == nil && math.Abs(wrongDec-secretVal) < 1.0 {
		t.Fatalf("user isolation broken: bob decrypted alice's value %v as %v", secretVal, wrongDec)
	}

	// Cross-profile parameter mismatch must fail.
	if _, err := cc.DecryptScalar(charlie.ParamsB64, charlie.SecretB64, aliceCT); err == nil {
		t.Error("expected cross-profile ciphertext decryption to fail")
	}

	// Invalid inputs must fail.
	if _, err := cc.EncryptScalar(alice.ParamsB64, alice.PublicB64, math.NaN()); err == nil {
		t.Error("expected NaN encryption to fail")
	}
	if _, err := cc.DecryptScalar(alice.ParamsB64, alice.SecretB64, "!!!not-base64!!!"); err == nil {
		t.Error("expected invalid base64 ciphertext to fail")
	}
	if _, err := cc.DecryptVector(alice.ParamsB64, alice.SecretB64, aliceCT, 0); err == nil {
		t.Error("expected length=0 to fail")
	}
}
