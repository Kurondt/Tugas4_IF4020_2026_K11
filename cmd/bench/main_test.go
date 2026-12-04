package main

import (
	"math"
	"math/big"
	"path/filepath"
	"testing"

	"tugas4-ckks-store/crypto"
)

func TestStatsAndNearestRankP95(t *testing.T) {
	// 30 samples: 1..30 -> ceil(0.95*30) = 29 -> 29 (0-indexed 28), median = (15+16)/2 = 15.5
	samples := make([]int64, 30)
	for i := 0; i < 30; i++ {
		samples[i] = int64(30 - i) // unsorted input
	}
	s := summarizeTimings(samples)
	if s.Count != 30 {
		t.Fatalf("Count=%d, want 30", s.Count)
	}
	if s.MinNs != 1 || s.MaxNs != 30 {
		t.Fatalf("Min/Max=(%d,%d), want (1,30)", s.MinNs, s.MaxNs)
	}
	if s.MedianNs != 15.5 {
		t.Fatalf("MedianNs=%v, want 15.5", s.MedianNs)
	}
	if s.P95Ns != 29 {
		t.Fatalf("P95Ns=%d, want 29", s.P95Ns)
	}
}

func TestComputeErrorsZeroAndNonZero(t *testing.T) {
	absErr, relPtr, relStr := computeErrors(big.NewRat(0, 1), 1e-9)
	if math.Abs(absErr-1e-9) > 1e-18 {
		t.Fatalf("absErr=%e, want 1e-9", absErr)
	}
	if relPtr != nil || relStr != "undefined" {
		t.Fatalf("expected relErr=nil and relStr='undefined' for y=0, got %v %q", relPtr, relStr)
	}

	absErr2, relPtr2, relStr2 := computeErrors(big.NewRat(1000, 1), 1000.5)
	if math.Abs(absErr2-0.5) > 1e-12 {
		t.Fatalf("absErr2=%e, want 0.5", absErr2)
	}
	if relPtr2 == nil || math.Abs(*relPtr2-5e-4) > 1e-12 || relStr2 == "undefined" {
		t.Fatalf("unexpected relErr for non-zero y: %v %q", relPtr2, relStr2)
	}
}

func TestFiveAccuracyChainsBothProfiles(t *testing.T) {
	pf, err := crypto.LoadProfiles(filepath.Join("..", "..", "config", "ckks_profiles.json"))
	if err != nil {
		t.Fatalf("LoadProfiles: %v", err)
	}
	cc := crypto.NewClientCrypto()
	se := crypto.NewServerEvaluator()

	for _, name := range []string{"profile_a", "profile_b"} {
		t.Run(name, func(t *testing.T) {
			kb, err := cc.GenerateKeys(pf.Profiles[name])
			if err != nil {
				t.Fatalf("GenerateKeys: %v", err)
			}
			results, err := runAccuracyChains(name, kb, cc, se)
			if err != nil {
				t.Fatalf("runAccuracyChains: %v", err)
			}

			// 5 chains, total ops = 5 + 6 + 5 + 7 + 8 = 31 ops + 5 initial step-0 entries = 36 rows.
			if len(results) != 36 {
				t.Fatalf("got %d step results, want 36", len(results))
			}

			zeroUndefinedCount := 0
			for _, r := range results {
				if r.AbsErr > 1e-1 {
					t.Errorf("%s step %d (%s): absErr=%.3e > 1e-1 (exact=%s, got=%.6f)",
						r.ChainID, r.Step, r.Description, r.AbsErr, r.ExactY, r.DecryptedY)
				}
				if r.ExactYFloat == 0 {
					if r.RelErrStr != "undefined" || r.RelErr != nil {
						t.Errorf("%s step %d: expected undefined rel err at y=0, got %q", r.ChainID, r.Step, r.RelErrStr)
					}
					zeroUndefinedCount++
				}
			}
			// 5 initial y=0 steps + 1 mid-chain exact y=0 step in chain_3 = 6 occurrences.
			if zeroUndefinedCount != 6 {
				t.Errorf("expected 6 exact y=0 steps with undefined rel_err, got %d", zeroUndefinedCount)
			}
		})
	}
}
