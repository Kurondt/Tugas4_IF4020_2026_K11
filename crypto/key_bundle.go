package crypto

import (
	"errors"
	"math"
)

// ValidateKeyBundle checks that a local backup matches its configured profile
// and can encrypt, evaluate and decrypt a small known value.
func ValidateKeyBundle(profile ProfileConfig, keys KeyBundle) error {
	expected, err := BuildCKKSParameters(profile)
	if err != nil {
		return err
	}
	params, err := decodeParams(keys.ParamsB64)
	if err != nil {
		return err
	}
	if !params.Equal(&expected) {
		return errors.New("key bundle parameters do not match the configured profile")
	}
	client := NewClientCrypto()
	evaluator := NewServerEvaluator()
	public := PublicArtifacts{ParamsB64: keys.ParamsB64, PublicB64: keys.PublicB64, RelinB64: keys.RelinB64}
	if err := evaluator.ValidateArtifacts(public); err != nil {
		return err
	}
	input, err := client.EncryptScalar(keys.ParamsB64, keys.PublicB64, 2)
	if err != nil {
		return err
	}
	result, err := evaluator.EvalTransact(public, input, input, 3, 0.25, 0.5)
	if err != nil {
		return err
	}
	bill, err := client.DecryptScalar(keys.ParamsB64, keys.SecretB64, result.BillCTB64)
	if err != nil {
		return err
	}
	balance, err := client.DecryptScalar(keys.ParamsB64, keys.SecretB64, result.BalanceCTB64)
	if err != nil {
		return err
	}
	if !(math.Abs(bill-4) <= 0.01 && math.Abs(balance-(-2)) <= 0.01) {
		return errors.New("key bundle did not reproduce the local validation values")
	}
	return nil
}
