package crypto

type ServerEvaluator interface {
	ValidateArtifacts(pub PublicArtifacts) error
	ValidateCiphertext(paramsB64, ctB64 string) error
	EvalTopup(pub PublicArtifacts, balanceCTB64, topupCTB64 string) (TopupEvalResult, error)
	EvalTransact(pub PublicArtifacts, balanceCTB64, qtyCTB64 string, price, discountRate, fixedCut float64) (TransactEvalResult, error)
	EvalBatchSIMD(pub PublicArtifacts, qtyVecCTB64 string, items []BatchItem) (BatchEvalResult, error)
}

func NewServerEvaluator() ServerEvaluator {
	return NewLattigoServerEvaluator()
}
