package crypto

type ClientCrypto interface {
	GenerateKeys(profile ProfileConfig) (KeyBundle, error)
	EncryptScalar(paramsB64, publicB64 string, value float64) (string, error)
	EncryptVector(paramsB64, publicB64 string, values []float64) (string, error)
	DecryptScalar(paramsB64, secretB64, ctB64 string) (float64, error)
	DecryptVector(paramsB64, secretB64, ctB64 string, length int) ([]float64, error)
}

func NewClientCrypto() ClientCrypto {
	return NewLattigoClientCrypto()
}
