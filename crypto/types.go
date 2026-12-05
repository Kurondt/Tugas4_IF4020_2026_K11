package crypto

type ProfileConfig struct {
	Name            string  `json:"name"`
	LogN            int     `json:"log_n"`
	LogQ            []int   `json:"log_q"`
	LogP            []int   `json:"log_p"`
	LogDefaultScale int     `json:"log_default_scale"`
	SecurityBits    int     `json:"security_bits"`
	ClientMaxAbs    float64 `json:"client_max_abs,omitempty"`
}

type KeyBundle struct {
	ParamsB64 string `json:"params_b64"`
	SecretB64 string `json:"secret_b64"`
	PublicB64 string `json:"public_b64"`
	RelinB64  string `json:"relin_b64"`
}

type PublicArtifacts struct {
	ParamsB64 string `json:"params_b64"`
	PublicB64 string `json:"public_b64"`
	RelinB64  string `json:"relin_b64"`
}

type TopupEvalResult struct {
	BalanceCTB64 string
	EvalTimeNs   int64
}

type TransactEvalResult struct {
	BillCTB64    string
	BalanceCTB64 string
	EvalTimeNs   int64
}

type BatchItem struct {
	Price        float64 `json:"price"`
	DiscountRate float64 `json:"discount_rate"`
	FixedCut     float64 `json:"fixed_cut"`
}

type BatchEvalResult struct {
	BillsCTB64 string
	Count      int
	EvalTimeNs int64
}
