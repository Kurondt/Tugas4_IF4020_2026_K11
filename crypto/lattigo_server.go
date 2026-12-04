package crypto

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

type lattigoServerEvaluator struct{}

func NewLattigoServerEvaluator() ServerEvaluator {
	return &lattigoServerEvaluator{}
}

func (s *lattigoServerEvaluator) ValidateArtifacts(pub PublicArtifacts) error {
	params, err := decodeParams(pub.ParamsB64)
	if err != nil {
		return err
	}
	if _, err := decodePublicKey(params, pub.PublicB64); err != nil {
		return err
	}
	if _, err := decodeRelinKey(params, pub.RelinB64); err != nil {
		return err
	}
	return nil
}

func (s *lattigoServerEvaluator) ValidateCiphertext(paramsB64, ctB64 string) error {
	params, err := decodeParams(paramsB64)
	if err != nil {
		return err
	}
	_, err = decodeCiphertext(params, ctB64)
	return err
}

func (s *lattigoServerEvaluator) EvalTopup(pub PublicArtifacts, balanceCTB64, topupCTB64 string) (TopupEvalResult, error) {
	params, err := decodeParams(pub.ParamsB64)
	if err != nil {
		return TopupEvalResult{}, err
	}
	rlk, err := decodeRelinKey(params, pub.RelinB64)
	if err != nil {
		return TopupEvalResult{}, err
	}
	balCT, err := decodeCiphertext(params, balanceCTB64)
	if err != nil {
		return TopupEvalResult{}, fmt.Errorf("invalid balance ciphertext: %w", err)
	}
	topCT, err := decodeCiphertext(params, topupCTB64)
	if err != nil {
		return TopupEvalResult{}, fmt.Errorf("invalid topup ciphertext: %w", err)
	}

	evk := rlwe.NewMemEvaluationKeySet(rlk)
	eval := ckks.NewEvaluator(params, evk)

	start := time.Now()
	if err := alignLevelsAndVerifyScale(eval, balCT, topCT); err != nil {
		return TopupEvalResult{}, fmt.Errorf("align balance and topup: %w", err)
	}
	newBalCT, err := eval.AddNew(balCT, topCT)
	if err != nil {
		return TopupEvalResult{}, fmt.Errorf("homomorphic topup add: %w", err)
	}
	evalNs := time.Since(start).Nanoseconds()

	outB64, err := marshalToB64(newBalCT)
	if err != nil {
		return TopupEvalResult{}, fmt.Errorf("marshal updated balance: %w", err)
	}
	return TopupEvalResult{
		BalanceCTB64: outB64,
		EvalTimeNs:   evalNs,
	}, nil
}

func (s *lattigoServerEvaluator) EvalTransact(pub PublicArtifacts, balanceCTB64, qtyCTB64 string, price, discountRate, fixedCut float64) (TransactEvalResult, error) {
	if err := validateFinite("price", price); err != nil {
		return TransactEvalResult{}, err
	}
	if err := validateFinite("discountRate", discountRate); err != nil {
		return TransactEvalResult{}, err
	}
	if err := validateFinite("fixedCut", fixedCut); err != nil {
		return TransactEvalResult{}, err
	}

	params, err := decodeParams(pub.ParamsB64)
	if err != nil {
		return TransactEvalResult{}, err
	}
	pk, err := decodePublicKey(params, pub.PublicB64)
	if err != nil {
		return TransactEvalResult{}, err
	}
	rlk, err := decodeRelinKey(params, pub.RelinB64)
	if err != nil {
		return TransactEvalResult{}, err
	}
	balCT, err := decodeCiphertext(params, balanceCTB64)
	if err != nil {
		return TransactEvalResult{}, fmt.Errorf("invalid balance ciphertext: %w", err)
	}
	qtyCT, err := decodeCiphertext(params, qtyCTB64)
	if err != nil {
		return TransactEvalResult{}, fmt.Errorf("invalid quantity ciphertext: %w", err)
	}
	if qtyCT.Level() < 2 {
		return TransactEvalResult{}, fmt.Errorf("quantity ciphertext level %d is insufficient for 2 multiplications", qtyCT.Level())
	}

	encoder := ckks.NewEncoder(params)
	encryptor := rlwe.NewEncryptor(params, pk)
	evk := rlwe.NewMemEvaluationKeySet(rlk)
	eval := ckks.NewEvaluator(params, evk)

	start := time.Now()

	// Algorithm 1:
	// 1. Encrypt price p at qtyCT.Level() with optimal scale so rescale restores DefaultScale().
	billCT, err := evalBillPipeline(
		params, encoder, encryptor, eval,
		qtyCT,
		[]float64{price},
		[]float64{1.0 - discountRate},
		[]float64{fixedCut},
	)
	if err != nil {
		return TransactEvalResult{}, err
	}

	// 2. Align balance and bill levels, then compute c'_b = c_b - c_t.
	if err := alignLevelsAndVerifyScale(eval, balCT, billCT); err != nil {
		return TransactEvalResult{}, fmt.Errorf("align balance and bill: %w", err)
	}
	newBalCT, err := eval.SubNew(balCT, billCT)
	if err != nil {
		return TransactEvalResult{}, fmt.Errorf("homomorphic balance subtract: %w", err)
	}

	evalNs := time.Since(start).Nanoseconds()

	billB64, err := marshalToB64(billCT)
	if err != nil {
		return TransactEvalResult{}, fmt.Errorf("marshal bill ciphertext: %w", err)
	}
	balB64, err := marshalToB64(newBalCT)
	if err != nil {
		return TransactEvalResult{}, fmt.Errorf("marshal updated balance ciphertext: %w", err)
	}

	return TransactEvalResult{
		BillCTB64:    billB64,
		BalanceCTB64: balB64,
		EvalTimeNs:   evalNs,
	}, nil
}

func (s *lattigoServerEvaluator) EvalBatchSIMD(pub PublicArtifacts, qtyVecCTB64 string, items []BatchItem) (BatchEvalResult, error) {
	if len(items) == 0 {
		return BatchEvalResult{}, errors.New("batch items must not be empty")
	}

	params, err := decodeParams(pub.ParamsB64)
	if err != nil {
		return BatchEvalResult{}, err
	}
	if len(items) > params.MaxSlots() {
		return BatchEvalResult{}, fmt.Errorf("batch size %d exceeds max slots %d", len(items), params.MaxSlots())
	}

	prices := make([]float64, len(items))
	factors := make([]float64, len(items))
	cuts := make([]float64, len(items))
	for i, it := range items {
		if err := validateFinite("price", it.Price); err != nil {
			return BatchEvalResult{}, fmt.Errorf("item[%d]: %w", i, err)
		}
		if err := validateFinite("discountRate", it.DiscountRate); err != nil {
			return BatchEvalResult{}, fmt.Errorf("item[%d]: %w", i, err)
		}
		if err := validateFinite("fixedCut", it.FixedCut); err != nil {
			return BatchEvalResult{}, fmt.Errorf("item[%d]: %w", i, err)
		}
		prices[i] = it.Price
		factors[i] = 1.0 - it.DiscountRate
		cuts[i] = it.FixedCut
	}

	pk, err := decodePublicKey(params, pub.PublicB64)
	if err != nil {
		return BatchEvalResult{}, err
	}
	rlk, err := decodeRelinKey(params, pub.RelinB64)
	if err != nil {
		return BatchEvalResult{}, err
	}
	qtyVecCT, err := decodeCiphertext(params, qtyVecCTB64)
	if err != nil {
		return BatchEvalResult{}, fmt.Errorf("invalid quantity vector ciphertext: %w", err)
	}
	if qtyVecCT.Level() < 2 {
		return BatchEvalResult{}, fmt.Errorf("quantity vector ciphertext level %d is insufficient for 2 multiplications", qtyVecCT.Level())
	}

	encoder := ckks.NewEncoder(params)
	encryptor := rlwe.NewEncryptor(params, pk)
	evk := rlwe.NewMemEvaluationKeySet(rlk)
	eval := ckks.NewEvaluator(params, evk)

	start := time.Now()
	billsCT, err := evalBillPipeline(params, encoder, encryptor, eval, qtyVecCT, prices, factors, cuts)
	if err != nil {
		return BatchEvalResult{}, err
	}
	evalNs := time.Since(start).Nanoseconds()

	billsB64, err := marshalToB64(billsCT)
	if err != nil {
		return BatchEvalResult{}, fmt.Errorf("marshal batch bills ciphertext: %w", err)
	}

	return BatchEvalResult{
		BillsCTB64: billsB64,
		Count:      len(items),
		EvalTimeNs: evalNs,
	}, nil
}

// evalBillPipeline computes t = (p * q * (1 - d)) - k using two ct*ct multiplications,
// each followed by relinearization and rescaling, working identically for scalar (len 1)
// and SIMD packed vectors (len > 1).
func evalBillPipeline(
	params ckks.Parameters,
	encoder *ckks.Encoder,
	encryptor *rlwe.Encryptor,
	eval *ckks.Evaluator,
	qtyCT *rlwe.Ciphertext,
	prices, discountFactors, fixedCuts []float64,
) (*rlwe.Ciphertext, error) {
	// Encrypt p at qtyCT.Level() with optimal scale so Rescale(c_p * c_q) restores DefaultScale.
	pScale := params.GetOptimalScalingFactor(qtyCT.Scale, params.DefaultScale(), qtyCT.Level())
	cP, err := encryptAtLevelAndScale(params, encoder, encryptor, prices, qtyCT.Level(), pScale)
	if err != nil {
		return nil, fmt.Errorf("encrypt price: %w", err)
	}

	// Multiplication 1: c_u = Rescale(MulRelin(c_p, c_q))
	cU, err := eval.MulRelinNew(cP, qtyCT)
	if err != nil {
		return nil, fmt.Errorf("mul price*qty: %w", err)
	}
	if err := eval.Rescale(cU, cU); err != nil {
		return nil, fmt.Errorf("rescale price*qty: %w", err)
	}

	// Encrypt (1 - d) at c_u.Level() with optimal scale so Rescale(c_u * c_d) restores DefaultScale.
	dScale := params.GetOptimalScalingFactor(cU.Scale, params.DefaultScale(), cU.Level())
	cD, err := encryptAtLevelAndScale(params, encoder, encryptor, discountFactors, cU.Level(), dScale)
	if err != nil {
		return nil, fmt.Errorf("encrypt discount factor: %w", err)
	}

	// Multiplication 2: c_v = Rescale(MulRelin(c_u, c_d))
	cV, err := eval.MulRelinNew(cU, cD)
	if err != nil {
		return nil, fmt.Errorf("mul subtotal*(1-d): %w", err)
	}
	if err := eval.Rescale(cV, cV); err != nil {
		return nil, fmt.Errorf("rescale subtotal*(1-d): %w", err)
	}

	// Encrypt fixed cut k at c_v.Level() and c_v.Scale, then compute c_t = c_v - c_k.
	cK, err := encryptAtLevelAndScale(params, encoder, encryptor, fixedCuts, cV.Level(), cV.Scale)
	if err != nil {
		return nil, fmt.Errorf("encrypt fixed cut: %w", err)
	}
	cT, err := eval.SubNew(cV, cK)
	if err != nil {
		return nil, fmt.Errorf("subtract fixed cut: %w", err)
	}

	return cT, nil
}

func encryptAtLevelAndScale(
	params ckks.Parameters,
	encoder *ckks.Encoder,
	encryptor *rlwe.Encryptor,
	values []float64,
	level int,
	scale rlwe.Scale,
) (*rlwe.Ciphertext, error) {
	pt := ckks.NewPlaintext(params, level)
	pt.Scale = scale
	if err := encoder.Encode(values, pt); err != nil {
		return nil, err
	}
	return encryptor.EncryptNew(pt)
}

func alignLevelsAndVerifyScale(eval *ckks.Evaluator, a, b *rlwe.Ciphertext) error {
	if a.Scale.Cmp(b.Scale) != 0 {
		return fmt.Errorf("ciphertext scale mismatch: %.6g vs %.6g", a.Scale.Float64(), b.Scale.Float64())
	}
	alignLevels(eval, a, b)
	return nil
}

func alignLevels(eval *ckks.Evaluator, a, b *rlwe.Ciphertext) {
	if a.Level() > b.Level() {
		eval.DropLevel(a, a.Level()-b.Level())
	} else if b.Level() > a.Level() {
		eval.DropLevel(b, b.Level()-a.Level())
	}
}

func validateFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%s must be a finite number", name)
	}
	return nil
}
