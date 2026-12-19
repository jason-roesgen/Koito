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

func (a *DurationAccumulator) Breakdown() DurationBreakdown {
	return NewDurationBreakdown(a.events, a.measured, a.estimated, a.fallback, a.estimateSeconds, a.fallbackSeconds, &a.measuredMS)
}
