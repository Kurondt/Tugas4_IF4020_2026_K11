package crypto

import (
	"errors"
	"fmt"
	"math"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

type lattigoClientCrypto struct{}

func NewLattigoClientCrypto() ClientCrypto {
	return &lattigoClientCrypto{}
}

func (c *lattigoClientCrypto) GenerateKeys(profile ProfileConfig) (KeyBundle, error) {
	params, err := BuildCKKSParameters(profile)
	if err != nil {
		return KeyBundle{}, err
	}

	kgen := rlwe.NewKeyGenerator(params)
	sk, pk := kgen.GenKeyPairNew()
	rlk := kgen.GenRelinearizationKeyNew(sk)

	paramsB64, err := marshalToB64(params)
	if err != nil {
		return KeyBundle{}, fmt.Errorf("marshal params: %w", err)
	}
	secretB64, err := marshalToB64(sk)
	if err != nil {
		return KeyBundle{}, fmt.Errorf("marshal secret key: %w", err)
	}
	publicB64, err := marshalToB64(pk)
	if err != nil {
		return KeyBundle{}, fmt.Errorf("marshal public key: %w", err)
	}
	relinB64, err := marshalToB64(rlk)
	if err != nil {
		return KeyBundle{}, fmt.Errorf("marshal relinearization key: %w", err)
	}

	return KeyBundle{
		ParamsB64: paramsB64,
		SecretB64: secretB64,
		PublicB64: publicB64,
		RelinB64:  relinB64,
	}, nil
}

func (c *lattigoClientCrypto) EncryptScalar(paramsB64, publicB64 string, value float64) (string, error) {
	return c.EncryptVector(paramsB64, publicB64, []float64{value})
}

func (c *lattigoClientCrypto) EncryptVector(paramsB64, publicB64 string, values []float64) (string, error) {
	if len(values) == 0 {
		return "", errors.New("values slice must not be empty")
	}
	for i, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "", fmt.Errorf("values[%d] is not a finite number", i)
		}
	}

	params, err := decodeParams(paramsB64)
	if err != nil {
		return "", err
	}
	if len(values) > params.MaxSlots() {
		return "", fmt.Errorf("vector length %d exceeds max slots %d", len(values), params.MaxSlots())
	}

	pk, err := decodePublicKey(params, publicB64)
	if err != nil {
		return "", err
	}

	encoder := ckks.NewEncoder(params)
	encryptor := rlwe.NewEncryptor(params, pk)

	pt := ckks.NewPlaintext(params, params.MaxLevel())
	if err := encoder.Encode(values, pt); err != nil {
		return "", fmt.Errorf("encode plaintext: %w", err)
	}

	ct, err := encryptor.EncryptNew(pt)
	if err != nil {
		return "", fmt.Errorf("encrypt plaintext: %w", err)
	}

	ctB64, err := marshalToB64(ct)
	if err != nil {
		return "", fmt.Errorf("marshal ciphertext: %w", err)
	}
	return ctB64, nil
}

func (c *lattigoClientCrypto) DecryptScalar(paramsB64, secretB64, ctB64 string) (float64, error) {
	vals, err := c.DecryptVector(paramsB64, secretB64, ctB64, 1)
	if err != nil {
		return 0, err
	}
	return vals[0], nil
}

func (c *lattigoClientCrypto) DecryptVector(paramsB64, secretB64, ctB64 string, length int) ([]float64, error) {
	if length <= 0 {
		return nil, errors.New("length must be positive")
	}

	params, err := decodeParams(paramsB64)
	if err != nil {
		return nil, err
	}
	if length > params.MaxSlots() {
		return nil, fmt.Errorf("requested length %d exceeds max slots %d", length, params.MaxSlots())
	}

	sk, err := decodeSecretKey(params, secretB64)
	if err != nil {
		return nil, err
	}

	ct, err := decodeCiphertext(params, ctB64)
	if err != nil {
		return nil, err
	}

	decryptor := rlwe.NewDecryptor(params, sk)
	encoder := ckks.NewEncoder(params)

	pt := decryptor.DecryptNew(ct)

	decoded := make([]float64, params.MaxSlots())
	if err := encoder.Decode(pt, decoded); err != nil {
		return nil, fmt.Errorf("decode plaintext: %w", err)
	}

	out := make([]float64, length)
	copy(out, decoded[:length])
	return out, nil
}
