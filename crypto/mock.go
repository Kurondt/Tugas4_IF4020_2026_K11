package crypto

import (
	"encoding/base64"
	"encoding/json"
	"errors"
)

type mockClientCrypto struct{}

type mockServerEvaluator struct{}

func mockEncode(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

func mockDecode(s string, dst any) error {
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

func (m *mockClientCrypto) GenerateKeys(profile ProfileConfig) (KeyBundle, error) {
	return KeyBundle{
		ParamsB64: base64.StdEncoding.EncodeToString([]byte("mock-params:" + profile.Name)),
		SecretB64: base64.StdEncoding.EncodeToString([]byte("mock-sk")),
		PublicB64: base64.StdEncoding.EncodeToString([]byte("mock-pk")),
		RelinB64:  base64.StdEncoding.EncodeToString([]byte("mock-rk")),
	}, nil
}

func (m *mockClientCrypto) EncryptScalar(paramsB64, publicB64 string, value float64) (string, error) {
	return mockEncode([]float64{value})
}

func (m *mockClientCrypto) EncryptVector(paramsB64, publicB64 string, values []float64) (string, error) {
	return mockEncode(values)
}

func (m *mockClientCrypto) DecryptScalar(paramsB64, secretB64, ctB64 string) (float64, error) {
	vals, err := m.DecryptVector(paramsB64, secretB64, ctB64, 1)
	if err != nil {
		return 0, err
	}
	return vals[0], nil
}

func (m *mockClientCrypto) DecryptVector(paramsB64, secretB64, ctB64 string, length int) ([]float64, error) {
	var vals []float64
	if err := mockDecode(ctB64, &vals); err != nil {
		return nil, err
	}
	out := make([]float64, length)
	for i := 0; i < length && i < len(vals); i++ {
		out[i] = vals[i]
	}
	return out, nil
}

func (m *mockServerEvaluator) ValidateArtifacts(pub PublicArtifacts) error {
	if pub.ParamsB64 == "" || pub.PublicB64 == "" || pub.RelinB64 == "" {
		return errors.New("missing public artifacts")
	}
	return nil
}

func (m *mockServerEvaluator) ValidateCiphertext(paramsB64, ctB64 string) error {
	var vals []float64
	return mockDecode(ctB64, &vals)
}

func (m *mockServerEvaluator) EvalTopup(pub PublicArtifacts, balanceCTB64, topupCTB64 string) (TopupEvalResult, error) {
	var bal, top []float64
	if err := mockDecode(balanceCTB64, &bal); err != nil || len(bal) == 0 {
		return TopupEvalResult{}, errors.New("invalid balance ciphertext")
	}
	if err := mockDecode(topupCTB64, &top); err != nil || len(top) == 0 {
		return TopupEvalResult{}, errors.New("invalid topup ciphertext")
	}
	out, err := mockEncode([]float64{bal[0] + top[0]})
	if err != nil {
		return TopupEvalResult{}, err
	}
	return TopupEvalResult{BalanceCTB64: out}, nil
}

func (m *mockServerEvaluator) EvalTransact(pub PublicArtifacts, balanceCTB64, qtyCTB64 string, price, discountRate, fixedCut float64) (TransactEvalResult, error) {
	var bal, qty []float64
	if err := mockDecode(balanceCTB64, &bal); err != nil || len(bal) == 0 {
		return TransactEvalResult{}, errors.New("invalid balance ciphertext")
	}
	if err := mockDecode(qtyCTB64, &qty); err != nil || len(qty) == 0 {
		return TransactEvalResult{}, errors.New("invalid quantity ciphertext")
	}
	bill := (price * qty[0] * (1.0 - discountRate)) - fixedCut
	billCT, err := mockEncode([]float64{bill})
	if err != nil {
		return TransactEvalResult{}, err
	}
	balCT, err := mockEncode([]float64{bal[0] - bill})
	if err != nil {
		return TransactEvalResult{}, err
	}
	return TransactEvalResult{BillCTB64: billCT, BalanceCTB64: balCT}, nil
}

func (m *mockServerEvaluator) EvalBatchSIMD(pub PublicArtifacts, qtyVecCTB64 string, items []BatchItem) (BatchEvalResult, error) {
	var qty []float64
	if err := mockDecode(qtyVecCTB64, &qty); err != nil {
		return BatchEvalResult{}, errors.New("invalid quantity vector")
	}
	bills := make([]float64, len(items))
	for i, it := range items {
		q := 0.0
		if i < len(qty) {
			q = qty[i]
		}
		bills[i] = (it.Price * q * (1.0 - it.DiscountRate)) - it.FixedCut
	}
	out, err := mockEncode(bills)
	if err != nil {
		return BatchEvalResult{}, err
	}
	return BatchEvalResult{BillsCTB64: out, Count: len(items)}, nil
}
