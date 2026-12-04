package main

import (
	"fmt"
	"math"
	"math/big"
	"slices"
)

type TimingSummary struct {
	Count    int     `json:"count"`
	MinNs    int64   `json:"min_ns"`
	MedianNs float64 `json:"median_ns"`
	P95Ns    int64   `json:"p95_ns"`
	MaxNs    int64   `json:"max_ns"`
	MeanNs   float64 `json:"mean_ns"`
}

func summarizeTimings(samples []int64) TimingSummary {
	if len(samples) == 0 {
		return TimingSummary{}
	}
	sorted := slices.Clone(samples)
	slices.Sort(sorted)

	var sum float64
	for _, v := range sorted {
		sum += float64(v)
	}

	return TimingSummary{
		Count:    len(sorted),
		MinNs:    sorted[0],
		MedianNs: medianSorted(sorted),
		P95Ns:    nearestRankSorted(sorted, 0.95),
		MaxNs:    sorted[len(sorted)-1],
		MeanNs:   sum / float64(len(sorted)),
	}
}

func medianSorted(sorted []int64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return float64(sorted[n/2])
	}
	return float64(sorted[n/2-1]+sorted[n/2]) / 2.0
}

// nearestRankSorted computes the 1-indexed nearest-rank percentile at position ceil(p * n).
func nearestRankSorted(sorted []int64, p float64) int64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	rank := int(math.Ceil(p * float64(n)))
	if rank < 1 {
		rank = 1
	}
	if rank > n {
		rank = n
	}
	return sorted[rank-1]
}

func computeErrors(exact *big.Rat, got float64) (absErr float64, relErr *float64, relErrStr string) {
	gotRat := new(big.Rat).SetFloat64(got)
	if gotRat == nil {
		return math.NaN(), nil, "NaN"
	}
	diff := new(big.Rat).Sub(exact, gotRat)
	diff.Abs(diff)
	absErr, _ = diff.Float64()

	if exact.Sign() == 0 {
		return absErr, nil, "undefined"
	}
	absExact := new(big.Rat).Abs(exact)
	relRat := new(big.Rat).Quo(diff, absExact)
	relVal, _ := relRat.Float64()
	return absErr, &relVal, fmt.Sprintf("%.6e", relVal)
}

func nsToMs(ns float64) float64 {
	return ns / 1e6
}
