package db

import (
	"errors"
	"math"
	"math/big"
)

// DurationAccumulator is the streaming counterpart of the overview's SQL
// aggregation. Breakdown uses the same units, evidence counts and null rules.
type DurationAccumulator struct {
	events, measured, estimated, fallback int64
	estimateSeconds, fallbackSeconds      int64
	measuredMS, scratch                   big.Int
}

func (a *DurationAccumulator) Add(catalogSeconds int64, measuredMS *int64) error {
	estimate := max(0, catalogSeconds)
	if a.events == math.MaxInt64 || estimate > math.MaxInt64-a.estimateSeconds {
		return errors.New("listening duration overflow")
	}
	if measuredMS != nil && *measuredMS < 0 {
		return errors.New("negative measured duration")
	}
	a.events++
	if estimate > 0 {
		a.estimated++
		a.estimateSeconds += estimate
	}
	if measuredMS != nil {
		a.measured++
		a.measuredMS.Add(&a.measuredMS, a.scratch.SetInt64(*measuredMS))
	} else if estimate > 0 {
		a.fallback++
		a.fallbackSeconds += estimate
	}
	return nil
}

// Merge combines disjoint events, or disjoint contributions to the same entity.
func (a *DurationAccumulator) Merge(other *DurationAccumulator) error {
	if other.events > math.MaxInt64-a.events || other.estimateSeconds > math.MaxInt64-a.estimateSeconds {
		return errors.New("listening duration overflow")
	}
	a.events += other.events
	a.measured += other.measured
	a.estimated += other.estimated
	a.fallback += other.fallback
	a.estimateSeconds += other.estimateSeconds
	a.fallbackSeconds += other.fallbackSeconds
	a.measuredMS.Add(&a.measuredMS, &other.measuredMS)
	return nil
}

func (a *DurationAccumulator) Breakdown() DurationBreakdown {
	return NewDurationBreakdown(a.events, a.measured, a.estimated, a.fallback, a.estimateSeconds, a.fallbackSeconds, &a.measuredMS)
}

// RankingMilliseconds returns an exact time score and preserves unavailable
// evidence. Callers must finish adding events before ranking the accumulators.
func (a *DurationAccumulator) RankingMilliseconds(mode DurationMode) *big.Int {
	switch mode {
	case DurationMeasured:
		if a.measured > 0 {
			return &a.measuredMS
		}
	case DurationHybrid:
		if a.measured > 0 || a.fallback > 0 {
			fallback := new(big.Int).Mul(big.NewInt(a.fallbackSeconds), big.NewInt(1000))
			return fallback.Add(fallback, &a.measuredMS)
		}
	default:
		if a.estimated > 0 {
			return new(big.Int).Mul(big.NewInt(a.estimateSeconds), big.NewInt(1000))
		}
	}
	return nil
}

func (a *DurationAccumulator) EstimatedSeconds() int64 { return a.estimateSeconds }
func (a *DurationAccumulator) Events() int64           { return a.events }
