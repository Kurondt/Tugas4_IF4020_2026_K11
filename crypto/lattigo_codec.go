package crypto

import (
	"encoding"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

func marshalToB64(m encoding.BinaryMarshaler) (string, error) {
	raw, err := m.MarshalBinary()
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

func unmarshalFromB64(b64 string, u encoding.BinaryUnmarshaler) (err error) {
	if b64 == "" {
		return errors.New("empty base64 payload")
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return fmt.Errorf("invalid base64: %w", err)
	}
	if len(raw) == 0 {
		return errors.New("empty binary payload")
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("binary unmarshal panicked on malformed input: %v", r)
		}
	}()
	if err = u.UnmarshalBinary(raw); err != nil {
		return fmt.Errorf("binary unmarshal failed: %w", err)
	}
	return nil
}

func decodeParams(paramsB64 string) (ckks.Parameters, error) {
	var params ckks.Parameters
	if err := unmarshalFromB64(paramsB64, &params); err != nil {
		return ckks.Parameters{}, fmt.Errorf("decode params: %w", err)
	}
	if params.N() == 0 || params.MaxLevel() < 0 {
		return ckks.Parameters{}, errors.New("decoded params are invalid")
	}
	return params, nil
}

func decodePublicKey(params ckks.Parameters, publicB64 string) (*rlwe.PublicKey, error) {
	pk := new(rlwe.PublicKey)
	if err := unmarshalFromB64(publicB64, pk); err != nil {
		return nil, fmt.Errorf("decode public key: %w", err)
	}
	if pk.Value[0].Q.N() != params.N() || pk.Value[1].Q.N() != params.N() {
		return nil, errors.New("public key ring degree does not match params")
	}
	if pk.LevelQ() > params.MaxLevel() {
		return nil, errors.New("public key level exceeds params max level")
	}
	return pk, nil
}

func decodeSecretKey(params ckks.Parameters, secretB64 string) (*rlwe.SecretKey, error) {
	sk := new(rlwe.SecretKey)
	if err := unmarshalFromB64(secretB64, sk); err != nil {
		return nil, fmt.Errorf("decode secret key: %w", err)
	}
	if sk.Value.Q.N() != params.N() {
		return nil, errors.New("secret key ring degree does not match params")
	}
	if sk.LevelQ() > params.MaxLevel() {
		return nil, errors.New("secret key level exceeds params max level")
	}
	return sk, nil
}

func decodeRelinKey(params ckks.Parameters, relinB64 string) (*rlwe.RelinearizationKey, error) {
	rlk := new(rlwe.RelinearizationKey)
	if err := unmarshalFromB64(relinB64, rlk); err != nil {
		return nil, fmt.Errorf("decode relinearization key: %w", err)
	}
	if len(rlk.Value) == 0 || len(rlk.Value[0]) == 0 || len(rlk.Value[0][0]) == 0 {
		return nil, errors.New("relinearization key is empty")
	}
	if rlk.Value[0][0][0].Q.N() != params.N() {
		return nil, errors.New("relinearization key ring degree does not match params")
	}
	if rlk.LevelQ() > params.MaxLevel() {
		return nil, errors.New("relinearization key level exceeds params max level")
	}
	return rlk, nil
}

func decodeCiphertext(params ckks.Parameters, ctB64 string) (*rlwe.Ciphertext, error) {
	ct := new(rlwe.Ciphertext)
	if err := unmarshalFromB64(ctB64, ct); err != nil {
		return nil, fmt.Errorf("decode ciphertext: %w", err)
	}
	if len(ct.Value) < 2 {
		return nil, errors.New("ciphertext has invalid degree")
	}
	for i := range ct.Value {
		if ct.Value[i].N() != params.N() {
			return nil, errors.New("ciphertext ring degree does not match params")
		}
	}
	if ct.Level() < 0 || ct.Level() > params.MaxLevel() {
		return nil, errors.New("ciphertext level is out of range for params")
	}
	return ct, nil
}
