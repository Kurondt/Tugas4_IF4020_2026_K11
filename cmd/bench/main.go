package main

import (
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"

	"tugas4-ckks-store/crypto"
)

type SystemInfo struct {
	OS             string `json:"os"`
	Arch           string `json:"arch"`
	NumCPU         int    `json:"num_cpu"`
	GoVersion      string `json:"go_version"`
	LattigoVersion string `json:"lattigo_version"`
	Timestamp      string `json:"timestamp"`
	WarmupRuns     int    `json:"warmup_runs"`
	MeasuredRuns   int    `json:"measured_runs"`
	ServerURL      string `json:"server_url,omitempty"`
}

type ArtifactSize struct {
	Profile     string  `json:"profile"`
	Artifact    string  `json:"artifact"`
	BinaryBytes int     `json:"binary_bytes"`
	BinaryKiB   float64 `json:"binary_kib"`
	Base64Bytes int     `json:"base64_bytes"`
	Base64KiB   float64 `json:"base64_kib"`
}

type MetricSeries struct {
	Profile   string        `json:"profile"`
	Category  string        `json:"category"`
	Operation string        `json:"operation"`
	Summary   TimingSummary `json:"summary"`
	SamplesNs []int64       `json:"samples_ns"`
}

type SIMDCompareRow struct {
	Profile        string        `json:"profile"`
	BatchSize      int           `json:"batch_size"`
	Mode           string        `json:"mode"` // "simd_batch" or "sequential"
	ClientEnc      TimingSummary `json:"client_enc"`
	ServerEvalPure TimingSummary `json:"server_eval_pure"`
	ServerTotal    TimingSummary `json:"server_total"`
	ClientDec      TimingSummary `json:"client_dec"`
	ReqCTB64Bytes  int           `json:"req_ct_b64_bytes"`
	RespCTB64Bytes int           `json:"resp_ct_b64_bytes"`
	MaxAbsErr      float64       `json:"max_abs_err"`
}

type ProfileReport struct {
	Profile  crypto.ProfileConfig `json:"profile"`
	Metrics  []MetricSeries       `json:"metrics"`
	Sizes    []ArtifactSize       `json:"sizes"`
	Accuracy []AccuracyStepResult `json:"accuracy"`
	SIMD     []SIMDCompareRow     `json:"simd"`
	E2E      *E2EBenchResult      `json:"e2e,omitempty"`
}

type FullReport struct {
	System   SystemInfo      `json:"system"`
	Profiles []ProfileReport `json:"profiles"`
}

func main() {
	profilesPath := flag.String("profiles", filepath.Join("config", "ckks_profiles.json"), "path to ckks_profiles.json")
	outDir := flag.String("out-dir", "benchmarks", "output directory for raw data and summary")
	warmup := flag.Int("warmup", 5, "number of warmup iterations")
	runs := flag.Int("runs", 30, "number of measured iterations")
	serverURL := flag.String("server-url", "", "optional running server URL (e.g. http://localhost:8080) for live E2E HTTP+DB timing")
	flag.Parse()

	if *runs < 30 {
		fmt.Fprintf(os.Stderr, "warning: spec requires at least 30 measured runs (got %d)\n", *runs)
	}
	if *warmup < 5 {
		fmt.Fprintf(os.Stderr, "warning: spec requires at least 5 warmup runs (got %d)\n", *warmup)
	}

	pf, err := crypto.LoadProfiles(*profilesPath)
	if err != nil {
		fatal("load profiles: %v", err)
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal("create out-dir: %v", err)
	}

	sysInfo := SystemInfo{
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		NumCPU:         runtime.NumCPU(),
		GoVersion:      runtime.Version(),
		LattigoVersion: detectLattigoVersion(),
		Timestamp:      time.Now().Format(time.RFC3339),
		WarmupRuns:     *warmup,
		MeasuredRuns:   *runs,
		ServerURL:      *serverURL,
	}

	profileNames := make([]string, 0, len(pf.Profiles))
	for name := range pf.Profiles {
		profileNames = append(profileNames, name)
	}
	sort.Strings(profileNames)

	cc := crypto.NewClientCrypto()
	se := crypto.NewServerEvaluator()

	report := FullReport{System: sysInfo}

	for _, name := range profileNames {
		prof := pf.Profiles[name]
		fmt.Printf("=== Benchmarking %s (log_n=%d, log_q=%v, scale=2^%d) ===\n",
			name, prof.LogN, prof.LogQ, prof.LogDefaultScale)

		pr, err := benchmarkProfile(prof, cc, se, *warmup, *runs, *serverURL)
		if err != nil {
			fatal("benchmark %s: %v", name, err)
		}
		report.Profiles = append(report.Profiles, pr)
	}

	if err := writeOutputs(*outDir, report); err != nil {
		fatal("write outputs: %v", err)
	}
	fmt.Printf("Done. Results written to %s/\n", *outDir)
}

func benchmarkProfile(
	prof crypto.ProfileConfig,
	cc crypto.ClientCrypto,
	se crypto.ServerEvaluator,
	warmup, runs int,
	serverURL string,
) (ProfileReport, error) {
	totalIters := warmup + runs
	var metrics []MetricSeries

	addMetric := func(category, op string, samples []int64) {
		metrics = append(metrics, MetricSeries{
			Profile:   prof.Name,
			Category:  category,
			Operation: op,
			Summary:   summarizeTimings(samples),
			SamplesNs: samples,
		})
	}

	// 1. Key Generation benchmark (separated from service ops).
	keygenSamples := make([]int64, 0, runs)
	var kb crypto.KeyBundle
	for i := 0; i < totalIters; i++ {
		start := time.Now()
		generated, err := cc.GenerateKeys(prof)
		elapsed := time.Since(start).Nanoseconds()
		if err != nil {
			return ProfileReport{}, fmt.Errorf("keygen: %w", err)
		}
		if i >= warmup {
			keygenSamples = append(keygenSamples, elapsed)
		}
		kb = generated
	}
	addMetric("keygen", "generate_params_sk_pk_rlk", keygenSamples)

	pub := crypto.PublicArtifacts{
		ParamsB64: kb.ParamsB64,
		PublicB64: kb.PublicB64,
		RelinB64:  kb.RelinB64,
	}

	// Identical inputs across both profiles (spec reference values).
	const (
		initBalVal = 100000.0
		topupVal   = 25000.50
		qtyVal     = 2.0
		priceVal   = 12500.0
		discVal    = 0.1
		cutVal     = 500.0
	)
	metaVec := []float64{1, 2, 3}

	// 2. Client Encryption & Decryption benchmarks.
	encScalarSamples := make([]int64, 0, runs)
	encVecSamples := make([]int64, 0, runs)
	decScalarSamples := make([]int64, 0, runs)
	decVecSamples := make([]int64, 0, runs)

	var balCT, topCT, qtyCT, metaCT string
	for i := 0; i < totalIters; i++ {
		start := time.Now()
		ct, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, initBalVal)
		elapsed := time.Since(start).Nanoseconds()
		if err != nil {
			return ProfileReport{}, err
		}
		if i >= warmup {
			encScalarSamples = append(encScalarSamples, elapsed)
		}
		balCT = ct

		start = time.Now()
		vct, err := cc.EncryptVector(kb.ParamsB64, kb.PublicB64, metaVec)
		elapsed = time.Since(start).Nanoseconds()
		if err != nil {
			return ProfileReport{}, err
		}
		if i >= warmup {
			encVecSamples = append(encVecSamples, elapsed)
		}
		metaCT = vct
	}

	topCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, topupVal)
	if err != nil {
		return ProfileReport{}, err
	}
	qtyCT, err = cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, qtyVal)
	if err != nil {
		return ProfileReport{}, err
	}

	// 3. Server Evaluation benchmarks (Topup & Transact).
	topupPureSamples := make([]int64, 0, runs)
	topupTotalSamples := make([]int64, 0, runs)
	txPureSamples := make([]int64, 0, runs)
	txTotalSamples := make([]int64, 0, runs)

	var lastTopRes crypto.TopupEvalResult
	var lastTxRes crypto.TransactEvalResult

	for i := 0; i < totalIters; i++ {
		start := time.Now()
		topRes, err := se.EvalTopup(pub, balCT, topCT)
		totalNs := time.Since(start).Nanoseconds()
		if err != nil {
			return ProfileReport{}, err
		}
		if i >= warmup {
			topupPureSamples = append(topupPureSamples, topRes.EvalTimeNs)
			topupTotalSamples = append(topupTotalSamples, totalNs)
		}
		lastTopRes = topRes

		start = time.Now()
		txRes, err := se.EvalTransact(pub, balCT, qtyCT, priceVal, discVal, cutVal)
		totalNs = time.Since(start).Nanoseconds()
		if err != nil {
			return ProfileReport{}, err
		}
		if i >= warmup {
			txPureSamples = append(txPureSamples, txRes.EvalTimeNs)
			txTotalSamples = append(txTotalSamples, totalNs)
		}
		lastTxRes = txRes
	}

	// Measure DecryptScalar on post-transaction balance and DecryptVector on metadata.
	for i := 0; i < totalIters; i++ {
		start := time.Now()
		if _, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, lastTxRes.BalanceCTB64); err != nil {
			return ProfileReport{}, err
		}
		elapsed := time.Since(start).Nanoseconds()
		if i >= warmup {
			decScalarSamples = append(decScalarSamples, elapsed)
		}

		start = time.Now()
		if _, err := cc.DecryptVector(kb.ParamsB64, kb.SecretB64, metaCT, len(metaVec)); err != nil {
			return ProfileReport{}, err
		}
		elapsed = time.Since(start).Nanoseconds()
		if i >= warmup {
			decVecSamples = append(decVecSamples, elapsed)
		}
	}

	addMetric("client_crypto", "encrypt_scalar", encScalarSamples)
	addMetric("client_crypto", "encrypt_vector_meta3", encVecSamples)
	addMetric("client_crypto", "decrypt_scalar", decScalarSamples)
	addMetric("client_crypto", "decrypt_vector_meta3", decVecSamples)
	addMetric("server_eval", "eval_topup_pure", topupPureSamples)
	addMetric("server_eval", "eval_topup_with_codec", topupTotalSamples)
	addMetric("server_eval", "eval_transact_pure", txPureSamples)
	addMetric("server_eval", "eval_transact_with_codec", txTotalSamples)

	// 4. Artifact Sizes (binary & base64).
	sizes := []ArtifactSize{
		measureArtifact(prof.Name, "params", kb.ParamsB64),
		measureArtifact(prof.Name, "secret_key", kb.SecretB64),
		measureArtifact(prof.Name, "public_key", kb.PublicB64),
		measureArtifact(prof.Name, "relin_key", kb.RelinB64),
		measureArtifact(prof.Name, "ct_balance_fresh", balCT),
		measureArtifact(prof.Name, "ct_balance_after_topup", lastTopRes.BalanceCTB64),
		measureArtifact(prof.Name, "ct_balance_after_transact", lastTxRes.BalanceCTB64),
		measureArtifact(prof.Name, "ct_quantity", qtyCT),
		measureArtifact(prof.Name, "ct_metadata", metaCT),
		measureArtifact(prof.Name, "ct_bill", lastTxRes.BillCTB64),
	}

	// 5. Accuracy chains (5 sequential chains per profile).
	accuracy, err := runAccuracyChains(prof.Name, kb, cc, se)
	if err != nil {
		return ProfileReport{}, err
	}

	// 6. Bonus SIMD batching comparison (2 and 8 items vs sequential).
	simdRows, simdSizes, err := benchmarkSIMD(prof.Name, kb, pub, cc, se, warmup, runs)
	if err != nil {
		return ProfileReport{}, err
	}
	sizes = append(sizes, simdSizes...)

	// 7. Optional live HTTP + SQLite E2E benchmark.
	var e2eRes *E2EBenchResult
	if serverURL != "" {
		res, err := runE2EBenchmark(serverURL, prof.Name, kb, cc, warmup, runs)
		if err != nil {
			return ProfileReport{}, err
		}
		e2eRes = &res
		addMetric("e2e_http", "topup_e2e", res.TopupSamples)
		addMetric("e2e_http", "transact_e2e", res.TxSamples)
		if len(res.Batch2Samp) > 0 {
			addMetric("e2e_http_simd", "batch_quote_2_e2e", res.Batch2Samp)
			addMetric("e2e_http_simd", "sequential_2_e2e", res.Seq2Samp)
		}
		if len(res.Batch8Samp) > 0 {
			addMetric("e2e_http_simd", "batch_quote_8_e2e", res.Batch8Samp)
			addMetric("e2e_http_simd", "sequential_8_e2e", res.Seq8Samp)
		}
	}

	return ProfileReport{
		Profile:  prof,
		Metrics:  metrics,
		Sizes:    sizes,
		Accuracy: accuracy,
		SIMD:     simdRows,
		E2E:      e2eRes,
	}, nil
}

func benchmarkSIMD(
	profName string,
	kb crypto.KeyBundle,
	pub crypto.PublicArtifacts,
	cc crypto.ClientCrypto,
	se crypto.ServerEvaluator,
	warmup, runs int,
) ([]SIMDCompareRow, []ArtifactSize, error) {
	allItems := []crypto.BatchItem{
		{Price: 12500, DiscountRate: 0.1, FixedCut: 500},
		{Price: 25000, DiscountRate: 0.0, FixedCut: 0},
		{Price: 18000, DiscountRate: 0.1, FixedCut: 0},
		{Price: 45000, DiscountRate: 0.0, FixedCut: 500},
		{Price: 12500, DiscountRate: 0.0, FixedCut: 0},
		{Price: 25000, DiscountRate: 0.1, FixedCut: 500},
		{Price: 18000, DiscountRate: 0.0, FixedCut: 500},
		{Price: 45000, DiscountRate: 0.1, FixedCut: 0},
	}
	allQtys := []float64{2, 1, 3, 1, 4, 2, 5, 2}

	zeroBalCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, 0.0)
	if err != nil {
		return nil, nil, err
	}

	var rows []SIMDCompareRow
	var extraSizes []ArtifactSize

	for _, batchSize := range []int{2, 8} {
		items := allItems[:batchSize]
		qtys := allQtys[:batchSize]
		totalIters := warmup + runs

		// SIMD batch timing.
		simdEnc := make([]int64, 0, runs)
		simdEvalPure := make([]int64, 0, runs)
		simdEvalTotal := make([]int64, 0, runs)
		simdDec := make([]int64, 0, runs)
		var lastReqCT, lastRespCT string
		var lastBatchDec []float64

		for i := 0; i < totalIters; i++ {
			t0 := time.Now()
			qCT, err := cc.EncryptVector(kb.ParamsB64, kb.PublicB64, qtys)
			encNs := time.Since(t0).Nanoseconds()
			if err != nil {
				return nil, nil, err
			}

			t1 := time.Now()
			bRes, err := se.EvalBatchSIMD(pub, qCT, items)
			evalTotNs := time.Since(t1).Nanoseconds()
			if err != nil {
				return nil, nil, err
			}

			t2 := time.Now()
			dec, err := cc.DecryptVector(kb.ParamsB64, kb.SecretB64, bRes.BillsCTB64, batchSize)
			decNs := time.Since(t2).Nanoseconds()
			if err != nil {
				return nil, nil, err
			}

			if i >= warmup {
				simdEnc = append(simdEnc, encNs)
				simdEvalPure = append(simdEvalPure, bRes.EvalTimeNs)
				simdEvalTotal = append(simdEvalTotal, evalTotNs)
				simdDec = append(simdDec, decNs)
			}
			lastReqCT = qCT
			lastRespCT = bRes.BillsCTB64
			lastBatchDec = dec
		}

		maxBatchErr := 0.0
		for j, it := range items {
			want := (it.Price * qtys[j] * (1.0 - it.DiscountRate)) - it.FixedCut
			if e := math.Abs(want - lastBatchDec[j]); e > maxBatchErr {
				maxBatchErr = e
			}
		}

		extraSizes = append(extraSizes,
			measureArtifact(profName, fmt.Sprintf("ct_simd_%d_qty", batchSize), lastReqCT),
			measureArtifact(profName, fmt.Sprintf("ct_simd_%d_bills", batchSize), lastRespCT),
		)

		rows = append(rows, SIMDCompareRow{
			Profile:        profName,
			BatchSize:      batchSize,
			Mode:           "simd_batch",
			ClientEnc:      summarizeTimings(simdEnc),
			ServerEvalPure: summarizeTimings(simdEvalPure),
			ServerTotal:    summarizeTimings(simdEvalTotal),
			ClientDec:      summarizeTimings(simdDec),
			ReqCTB64Bytes:  len(lastReqCT),
			RespCTB64Bytes: len(lastRespCT),
			MaxAbsErr:      maxBatchErr,
		})

		// Sequential 1-by-1 timing for the same N items.
		seqEnc := make([]int64, 0, runs)
		seqEvalPure := make([]int64, 0, runs)
		seqEvalTotal := make([]int64, 0, runs)
		seqDec := make([]int64, 0, runs)
		var seqReqBytes, seqRespBytes int
		maxSeqErr := 0.0

		for i := 0; i < totalIters; i++ {
			var encSum, pureSum, totSum, decSum int64
			reqBytesIter, respBytesIter := 0, 0

			for j, it := range items {
				t0 := time.Now()
				qCT, err := cc.EncryptScalar(kb.ParamsB64, kb.PublicB64, qtys[j])
				encSum += time.Since(t0).Nanoseconds()
				if err != nil {
					return nil, nil, err
				}
				reqBytesIter += len(qCT)

				t1 := time.Now()
				txRes, err := se.EvalTransact(pub, zeroBalCT, qCT, it.Price, it.DiscountRate, it.FixedCut)
				totSum += time.Since(t1).Nanoseconds()
				if err != nil {
					return nil, nil, err
				}
				pureSum += txRes.EvalTimeNs
				respBytesIter += len(txRes.BillCTB64)

				t2 := time.Now()
				dec, err := cc.DecryptScalar(kb.ParamsB64, kb.SecretB64, txRes.BillCTB64)
				decSum += time.Since(t2).Nanoseconds()
				if err != nil {
					return nil, nil, err
				}

				if i == totalIters-1 {
					want := (it.Price * qtys[j] * (1.0 - it.DiscountRate)) - it.FixedCut
					if e := math.Abs(want - dec); e > maxSeqErr {
						maxSeqErr = e
					}
				}
			}

			if i >= warmup {
				seqEnc = append(seqEnc, encSum)
				seqEvalPure = append(seqEvalPure, pureSum)
				seqEvalTotal = append(seqEvalTotal, totSum)
				seqDec = append(seqDec, decSum)
			}
			seqReqBytes = reqBytesIter
			seqRespBytes = respBytesIter
		}

		rows = append(rows, SIMDCompareRow{
			Profile:        profName,
			BatchSize:      batchSize,
			Mode:           "sequential",
			ClientEnc:      summarizeTimings(seqEnc),
			ServerEvalPure: summarizeTimings(seqEvalPure),
			ServerTotal:    summarizeTimings(seqEvalTotal),
			ClientDec:      summarizeTimings(seqDec),
			ReqCTB64Bytes:  seqReqBytes,
			RespCTB64Bytes: seqRespBytes,
			MaxAbsErr:      maxSeqErr,
		})
	}

	return rows, extraSizes, nil
}

func measureArtifact(profile, name, b64 string) ArtifactSize {
	raw, _ := base64.StdEncoding.DecodeString(b64)
	return ArtifactSize{
		Profile:     profile,
		Artifact:    name,
		BinaryBytes: len(raw),
		BinaryKiB:   float64(len(raw)) / 1024.0,
		Base64Bytes: len(b64),
		Base64KiB:   float64(len(b64)) / 1024.0,
	}
}

func detectLattigoVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range bi.Deps {
			if strings.HasPrefix(dep.Path, "github.com/tuneinsight/lattigo/") {
				return dep.Path + "@" + dep.Version
			}
		}
	}
	return "github.com/tuneinsight/lattigo/v6"
}

func writeOutputs(outDir string, report FullReport) error {
	// 1. JSON report
	jsonBytes, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "report.json"), jsonBytes, 0o644); err != nil {
		return err
	}

	// 2. Raw timing CSV
	if err := writePerfCSV(filepath.Join(outDir, "perf_raw.csv"), report); err != nil {
		return err
	}

	// 3. Accuracy chains CSV
	if err := writeAccuracyCSV(filepath.Join(outDir, "accuracy_chains.csv"), report); err != nil {
		return err
	}

	// 4. Artifact sizes CSV
	if err := writeSizesCSV(filepath.Join(outDir, "artifact_sizes.csv"), report); err != nil {
		return err
	}

	// 5. SIMD comparison CSV
	if err := writeSIMDCSV(filepath.Join(outDir, "simd_comparison.csv"), report); err != nil {
		return err
	}

	// 6. Human-readable Markdown summary
	return writeMarkdownSummary(filepath.Join(outDir, "summary.md"), report)
}

func writePerfCSV(path string, report FullReport) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()

	_ = w.Write([]string{"profile", "category", "operation", "run_index", "duration_ns", "duration_ms"})
	for _, pr := range report.Profiles {
		for _, m := range pr.Metrics {
			for idx, ns := range m.SamplesNs {
				_ = w.Write([]string{
					m.Profile,
					m.Category,
					m.Operation,
					strconv.Itoa(idx + 1),
					strconv.FormatInt(ns, 10),
					fmt.Sprintf("%.6f", nsToMs(float64(ns))),
				})
			}
		}
	}
	return w.Error()
}

func writeAccuracyCSV(path string, report FullReport) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()

	_ = w.Write([]string{
		"profile", "chain_id", "chain_ops", "step", "op_type", "description",
		"exact_y", "decrypted_y_hat", "abs_err", "rel_err", "bill_exact", "bill_hat", "bill_abs_err",
	})
	for _, pr := range report.Profiles {
		for _, a := range pr.Accuracy {
			billHatStr, billErrStr := "", ""
			if a.BillHat != nil {
				billHatStr = fmt.Sprintf("%.10f", *a.BillHat)
			}
			if a.BillAbsErr != nil {
				billErrStr = fmt.Sprintf("%.6e", *a.BillAbsErr)
			}
			_ = w.Write([]string{
				a.Profile,
				a.ChainID,
				strconv.Itoa(a.ChainOps),
				strconv.Itoa(a.Step),
				a.OpType,
				a.Description,
				a.ExactY,
				fmt.Sprintf("%.10f", a.DecryptedY),
				fmt.Sprintf("%.6e", a.AbsErr),
				a.RelErrStr,
				a.BillExact,
				billHatStr,
				billErrStr,
			})
		}
	}
	return w.Error()
}

func writeSizesCSV(path string, report FullReport) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()

	_ = w.Write([]string{"profile", "artifact", "binary_bytes", "binary_kib", "base64_bytes", "base64_kib"})
	for _, pr := range report.Profiles {
		for _, s := range pr.Sizes {
			_ = w.Write([]string{
				s.Profile,
				s.Artifact,
				strconv.Itoa(s.BinaryBytes),
				fmt.Sprintf("%.2f", s.BinaryKiB),
				strconv.Itoa(s.Base64Bytes),
				fmt.Sprintf("%.2f", s.Base64KiB),
			})
		}
	}
	return w.Error()
}

func writeSIMDCSV(path string, report FullReport) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()

	_ = w.Write([]string{
		"profile", "batch_size", "mode",
		"enc_median_ms", "enc_p95_ms",
		"eval_pure_median_ms", "eval_pure_p95_ms",
		"eval_total_median_ms", "eval_total_p95_ms",
		"dec_median_ms", "dec_p95_ms",
		"req_ct_b64_bytes", "resp_ct_b64_bytes", "max_abs_err",
	})
	for _, pr := range report.Profiles {
		for _, row := range pr.SIMD {
			_ = w.Write([]string{
				row.Profile,
				strconv.Itoa(row.BatchSize),
				row.Mode,
				fmt.Sprintf("%.3f", nsToMs(row.ClientEnc.MedianNs)),
				fmt.Sprintf("%.3f", nsToMs(float64(row.ClientEnc.P95Ns))),
				fmt.Sprintf("%.3f", nsToMs(row.ServerEvalPure.MedianNs)),
				fmt.Sprintf("%.3f", nsToMs(float64(row.ServerEvalPure.P95Ns))),
				fmt.Sprintf("%.3f", nsToMs(row.ServerTotal.MedianNs)),
				fmt.Sprintf("%.3f", nsToMs(float64(row.ServerTotal.P95Ns))),
				fmt.Sprintf("%.3f", nsToMs(row.ClientDec.MedianNs)),
				fmt.Sprintf("%.3f", nsToMs(float64(row.ClientDec.P95Ns))),
				strconv.Itoa(row.ReqCTB64Bytes),
				strconv.Itoa(row.RespCTB64Bytes),
				fmt.Sprintf("%.6e", row.MaxAbsErr),
			})
		}
	}
	return w.Error()
}

func writeMarkdownSummary(path string, report FullReport) error {
	var b strings.Builder
	b.WriteString("# CKKS Benchmark & Accuracy Report\n\n")
	b.WriteString("## Environment\n")
	fmt.Fprintf(&b, "- **OS / Arch**: %s / %s (%d CPUs)\n", report.System.OS, report.System.Arch, report.System.NumCPU)
	fmt.Fprintf(&b, "- **Runtime**: %s\n", report.System.GoVersion)
	fmt.Fprintf(&b, "- **Library**: %s\n", report.System.LattigoVersion)
	fmt.Fprintf(&b, "- **Methodology**: %d warmup runs + %d measured runs, monotonic clock, nearest-rank P95 (`ceil(0.95*n)`)\n",
		report.System.WarmupRuns, report.System.MeasuredRuns)
	fmt.Fprintf(&b, "- **Timestamp**: %s\n\n", report.System.Timestamp)

	for _, pr := range report.Profiles {
		fmt.Fprintf(&b, "## Profile: `%s` (N=%d, LogQ=%v, LogP=%v, Scale=2^%d, %d-bit)\n\n",
			pr.Profile.Name, 1<<pr.Profile.LogN, pr.Profile.LogQ, pr.Profile.LogP, pr.Profile.LogDefaultScale, pr.Profile.SecurityBits)

		b.WriteString("### Latency (ms)\n\n")
		b.WriteString("| Category | Operation | Median (ms) | P95 (ms) | Min (ms) | Max (ms) |\n")
		b.WriteString("|---|---|---:|---:|---:|---:|\n")
		for _, m := range pr.Metrics {
			fmt.Fprintf(&b, "| %s | %s | %.3f | %.3f | %.3f | %.3f |\n",
				m.Category, m.Operation,
				nsToMs(m.Summary.MedianNs), nsToMs(float64(m.Summary.P95Ns)),
				nsToMs(float64(m.Summary.MinNs)), nsToMs(float64(m.Summary.MaxNs)))
		}
		b.WriteString("\n")

		b.WriteString("### Serialized Artifact Sizes\n\n")
		b.WriteString("| Artifact | Binary (bytes) | Binary (KiB) | Base64 (bytes) | Base64 (KiB) |\n")
		b.WriteString("|---|---:|---:|---:|---:|\n")
		for _, s := range pr.Sizes {
			fmt.Fprintf(&b, "| %s | %d | %.2f | %d | %.2f |\n",
				s.Artifact, s.BinaryBytes, s.BinaryKiB, s.Base64Bytes, s.Base64KiB)
		}
		b.WriteString("\n")

		b.WriteString("### Bonus: SIMD Batching vs Sequential\n\n")
		b.WriteString("| Batch | Mode | Enc Med (ms) | Eval Pure Med (ms) | Eval Pure P95 (ms) | Dec Med (ms) | Req CT B64 (B) | Resp CT B64 (B) | Max Abs Err |\n")
		b.WriteString("|---:|---|---:|---:|---:|---:|---:|---:|---:|\n")
		for _, row := range pr.SIMD {
			fmt.Fprintf(&b, "| %d | %s | %.3f | %.3f | %.3f | %.3f | %d | %d | %.3e |\n",
				row.BatchSize, row.Mode,
				nsToMs(row.ClientEnc.MedianNs),
				nsToMs(row.ServerEvalPure.MedianNs),
				nsToMs(float64(row.ServerEvalPure.P95Ns)),
				nsToMs(row.ClientDec.MedianNs),
				row.ReqCTB64Bytes, row.RespCTB64Bytes, row.MaxAbsErr)
		}
		b.WriteString("\n")

		b.WriteString("### Accuracy Chains (5 Sequential Chains)\n\n")
		b.WriteString("| Chain | Ops | Step | Op | Description | Exact y | Decrypted y_hat | Abs Err | Rel Err |\n")
		b.WriteString("|---|---:|---:|---|---|---:|---:|---:|---:|\n")
		for _, a := range pr.Accuracy {
			fmt.Fprintf(&b, "| %s | %d | %d | %s | %s | %s | %.8f | %.3e | %s |\n",
				a.ChainID, a.ChainOps, a.Step, a.OpType, a.Description, a.ExactY, a.DecryptedY, a.AbsErr, a.RelErrStr)
		}
		b.WriteString("\n")
	}

	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
