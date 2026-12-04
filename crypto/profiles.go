package crypto

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

type ProfilesFile struct {
	DefaultProfile string                   `json:"default_profile"`
	Profiles       map[string]ProfileConfig `json:"profiles"`
}

var maxLogQP128 = map[int]int{
	12: 109,
	13: 218,
	14: 438,
	15: 881,
	16: 1770,
}

func LoadProfiles(path string) (ProfilesFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ProfilesFile{}, fmt.Errorf("read profiles file: %w", err)
	}
	var pf ProfilesFile
	if err := json.Unmarshal(raw, &pf); err != nil {
		return ProfilesFile{}, fmt.Errorf("parse profiles JSON: %w", err)
	}
	if len(pf.Profiles) == 0 {
		return ProfilesFile{}, errors.New("profiles file contains no profiles")
	}
	return pf, nil
}

// ProfileByName looks up a named profile (or DefaultProfile when name is empty).
func (pf ProfilesFile) ProfileByName(name string) (ProfileConfig, error) {
	if name == "" {
		name = pf.DefaultProfile
	}
	prof, ok := pf.Profiles[name]
	if !ok {
		return ProfileConfig{}, fmt.Errorf("unknown CKKS profile %q", name)
	}
	return prof, nil
}

func BuildCKKSParameters(profile ProfileConfig) (ckks.Parameters, error) {
	if profile.LogN <= 0 {
		return ckks.Parameters{}, errors.New("invalid profile: log_n must be positive")
	}
	if len(profile.LogQ) < 3 {
		return ckks.Parameters{}, errors.New("invalid profile: log_q must have at least 3 moduli for depth >= 2")
	}
	if len(profile.LogP) < 1 {
		return ckks.Parameters{}, errors.New("invalid profile: log_p must have at least 1 auxiliary modulus")
	}
	if profile.LogDefaultScale <= 0 {
		return ckks.Parameters{}, errors.New("invalid profile: log_default_scale must be positive")
	}

	params, err := ckks.NewParametersFromLiteral(ckks.ParametersLiteral{
		LogN:            profile.LogN,
		LogQ:            profile.LogQ,
		LogP:            profile.LogP,
		LogDefaultScale: profile.LogDefaultScale,
	})
	if err != nil {
		return ckks.Parameters{}, fmt.Errorf("create CKKS parameters: %w", err)
	}

	if params.MaxLevel() < 2 {
		return ckks.Parameters{}, fmt.Errorf("insufficient multiplicative depth: got %d, need >= 2", params.MaxLevel())
	}

	// Enforce 128-bit RLWE security bound when requested (default 128).
	secBits := profile.SecurityBits
	if secBits == 0 {
		secBits = 128
	}
	if secBits >= 128 {
		maxQP, ok := maxLogQP128[profile.LogN]
		if !ok {
			return ckks.Parameters{}, fmt.Errorf("unsupported log_n=%d for 128-bit security check", profile.LogN)
		}
		if params.LogQP() > float64(maxQP) {
			return ckks.Parameters{}, fmt.Errorf(
				"profile %q violates 128-bit RLWE security: log2(QP)=%.2f exceeds max %d for log_n=%d",
				profile.Name, params.LogQP(), maxQP, profile.LogN,
			)
		}
	}

	return params, nil
}
