package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"tugas4-ckks-store/crypto"
)

type E2EBenchResult struct {
	TopupE2E     TimingSummary `json:"topup_e2e"`
	TransactE2E  TimingSummary `json:"transact_e2e"`
	SIMDBatch2   TimingSummary `json:"simd_batch_2_e2e,omitempty"`
	SIMDBatch8   TimingSummary `json:"simd_batch_8_e2e,omitempty"`
	SIMDSeq2     TimingSummary `json:"simd_seq_2_e2e,omitempty"`
	SIMDSeq8     TimingSummary `json:"simd_seq_8_e2e,omitempty"`
	TopupSamples []int64       `json:"-"`
	TxSamples    []int64       `json:"-"`
	Batch2Samp   []int64       `json:"-"`
	Batch8Samp   []int64       `json:"-"`
	Seq2Samp     []int64       `json:"-"`
	Seq8Samp     []int64       `json:"-"`
}

func postJSON(client *http.Client, url string, body any, out any) (int, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	resp, err := client.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("HTTP %d from %s: %s", resp.StatusCode, url, strings.TrimSpace(string(respBytes)))
	}
	if out != nil {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return resp.StatusCode, fmt.Errorf("decode response from %s: %w", url, err)
		}
	}
	return resp.StatusCode, nil
}

// runE2EBenchmark exercises the real HTTP + DB endpoints on a running server
// (Activate -> Topup x(warmup+runs) -> Transact x(warmup+runs), plus /batch-quote if implemented).
func runE2EBenchmark(serverURL, profileName string, kb crypto.KeyBundle, cc crypto.ClientCrypto, warmup, runs int) (E2EBenchResult, error) {
	base := strings.TrimRight(serverURL, "/")
	httpClient := &http.Client{Timeout: 30 * time.Second}
	userID := fmt.Sprintf("bench_%s_%d", profileName, time.Now().UnixNano())

	initBalCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 0.0)
	if err != nil {
		return E2EBenchResult{}, err
	}

	_, err = postJSON(httpClient, base+"/activate", map[string]string{
		"user_id":                userID,
		"params_b64":             kb.ParamsB64,
		"public_key_b64":         kb.PublicB64,
		"relin_key_b64":          kb.RelinB64,
		"initial_balance_ct_b64": initBalCT,
	}, nil)
	if err != nil {
		return E2EBenchResult{}, fmt.Errorf("E2E /activate failed: %w", err)
	}

	topupSamples := make([]int64, 0, runs)
	for i := 0; i < warmup+runs; i++ {
		start := time.Now()
		amtCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 10000.0)
		if err != nil {
			return E2EBenchResult{}, err
		}
		var resp struct {
			BalanceCTB64 string `json:"balance_ct_b64"`
		}
		if _, err := postJSON(httpClient, base+"/topup", map[string]string{
			"user_id":       userID,
			"amount_ct_b64": amtCT,
		}, &resp); err != nil {
			return E2EBenchResult{}, fmt.Errorf("E2E /topup failed: %w", err)
		}
		if _, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, resp.BalanceCTB64); err != nil {
			return E2EBenchResult{}, err
		}
		elapsed := time.Since(start).Nanoseconds()
		if i >= warmup {
			topupSamples = append(topupSamples, elapsed)
		}
	}

	txSamples := make([]int64, 0, runs)
	for i := 0; i < warmup+runs; i++ {
		start := time.Now()
		qtyCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 2.0)
		if err != nil {
			return E2EBenchResult{}, err
		}
		metaCT, err := cc.EncryptVector(kb.ParamsB64, kb.PublicB64, []float64{1, 2, 3})
		if err != nil {
			return E2EBenchResult{}, err
		}
		var resp struct {
			BillCTB64    string `json:"bill_ct_b64"`
			BalanceCTB64 string `json:"balance_ct_b64"`
		}
		if _, err := postJSON(httpClient, base+"/transact", map[string]string{
			"user_id":         userID,
			"product_id":      "PRD-001",
			"discount_code":   "COMBO10",
			"quantity_ct_b64": qtyCT,
			"metadata_ct_b64": metaCT,
		}, &resp); err != nil {
			return E2EBenchResult{}, fmt.Errorf("E2E /transact failed: %w", err)
		}
		if _, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, resp.BillCTB64); err != nil {
			return E2EBenchResult{}, err
		}
		if _, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, resp.BalanceCTB64); err != nil {
			return E2EBenchResult{}, err
		}
		elapsed := time.Since(start).Nanoseconds()
		if i >= warmup {
			txSamples = append(txSamples, elapsed)
		}
	}

	result := E2EBenchResult{
		TopupE2E:     summarizeTimings(topupSamples),
		TransactE2E:  summarizeTimings(txSamples),
		TopupSamples: topupSamples,
		TxSamples:    txSamples,
	}

	// Bonus SIMD E2E (/batch-quote vs sequential /transact) for 2 and 8 items.
	catalogItems := []struct {
		ProductID    string `json:"product_id"`
		DiscountCode string `json:"discount_code"`
		ProdNumID    float64
		DiscNumID    float64
		Qty          float64
	}{
		{"PRD-001", "COMBO10", 1, 3, 2},
		{"PRD-002", "NONE", 2, 0, 1},
		{"PRD-003", "DISC10", 3, 1, 3},
		{"PRD-004", "CUT500", 4, 2, 1},
		{"PRD-001", "NONE", 1, 0, 4},
		{"PRD-002", "COMBO10", 2, 3, 2},
		{"PRD-003", "CUT500", 3, 2, 5},
		{"PRD-004", "DISC10", 4, 1, 2},
	}

	for _, batchSize := range []int{2, 8} {
		type reqItem struct {
			ProductID    string `json:"product_id"`
			DiscountCode string `json:"discount_code"`
		}
		itemsPayload := make([]reqItem, batchSize)
		qtys := make([]float64, batchSize)
		for j := 0; j < batchSize; j++ {
			itemsPayload[j] = reqItem{
				ProductID:    catalogItems[j].ProductID,
				DiscountCode: catalogItems[j].DiscountCode,
			}
			qtys[j] = catalogItems[j].Qty
		}

		batchSamples := make([]int64, 0, runs)
		simdSupported := true
		for i := 0; i < warmup+runs; i++ {
			start := time.Now()
			qCT, err := cc.EncryptVector(kb.ParamsB64, kb.PublicB64, qtys)
			if err != nil {
				return E2EBenchResult{}, err
			}
			var resp struct {
				Count      int    `json:"count"`
				BillsCTB64 string `json:"bills_ct_b64"`
			}
			status, err := postJSON(httpClient, base+"/batch-quote", map[string]any{
				"user_id":           userID,
				"items":             itemsPayload,
				"quantities_ct_b64": qCT,
			}, &resp)
			if err != nil {
				if status == http.StatusNotImplemented || status == http.StatusNotFound {
					simdSupported = false
					break
				}
				return E2EBenchResult{}, fmt.Errorf("E2E /batch-quote(%d) failed: %w", batchSize, err)
			}
			if _, err := cc.DecryptVector(kb.ParamsB64, kb.SecretB64, resp.BillsCTB64, batchSize); err != nil {
				return E2EBenchResult{}, err
			}
			if i >= warmup {
				batchSamples = append(batchSamples, time.Since(start).Nanoseconds())
			}
		}
		if !simdSupported {
			break
		}

		seqSamples := make([]int64, 0, runs)
		for i := 0; i < warmup+runs; i++ {
			start := time.Now()
			for j := 0; j < batchSize; j++ {
				it := catalogItems[j]
				qCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, it.Qty)
				if err != nil {
					return E2EBenchResult{}, err
				}
				mCT, err := cc.EncryptVector(kb.ParamsB64, kb.PublicB64, []float64{it.ProdNumID, it.Qty, it.DiscNumID})
				if err != nil {
					return E2EBenchResult{}, err
				}
				var resp struct {
					BillCTB64    string `json:"bill_ct_b64"`
					BalanceCTB64 string `json:"balance_ct_b64"`
				}
				if _, err := postJSON(httpClient, base+"/transact", map[string]string{
					"user_id":         userID,
					"product_id":      it.ProductID,
					"discount_code":   it.DiscountCode,
					"quantity_ct_b64": qCT,
					"metadata_ct_b64": mCT,
				}, &resp); err != nil {
					return E2EBenchResult{}, fmt.Errorf("E2E seq /transact(%d) failed: %w", batchSize, err)
				}
				if _, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, resp.BillCTB64); err != nil {
					return E2EBenchResult{}, err
				}
			}
			if i >= warmup {
				seqSamples = append(seqSamples, time.Since(start).Nanoseconds())
			}
		}

		if batchSize == 2 {
			result.SIMDBatch2 = summarizeTimings(batchSamples)
			result.SIMDSeq2 = summarizeTimings(seqSamples)
			result.Batch2Samp = batchSamples
			result.Seq2Samp = seqSamples
		} else {
			result.SIMDBatch8 = summarizeTimings(batchSamples)
			result.SIMDSeq8 = summarizeTimings(seqSamples)
			result.Batch8Samp = batchSamples
			result.Seq8Samp = seqSamples
		}
	}

	return result, nil
}
