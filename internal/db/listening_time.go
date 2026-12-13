package db

import (
	"errors"
	"math"
)

// ListeningTime accumulates eligible events in integer milliseconds. The measured
// total has meaning only alongside MeasuredEvents. FallbackMS counts estimates
// used only for events without measurements. No existing API switches to this metric.
type ListeningTime struct {
	Events, MeasuredEvents, FallbackEvents int64
	EstimatedMS, MeasuredMS, FallbackMS    int64
}

func (t ListeningTime) BestAvailableMS() int64 { return t.MeasuredMS + t.FallbackMS }

// Add leaves the accumulator unchanged on invalid input or arithmetic overflow.
func (t *ListeningTime) Add(catalogSeconds int64, measuredMS *int64) error {
	if measuredMS != nil && *measuredMS < 0 {
		return errors.New("negative measured duration")
	}
	if t.Events == math.MaxInt64 || catalogSeconds > math.MaxInt64/1000 {
		return errors.New("listening time overflow")
	}
	estimate := max(catalogSeconds, 0) * 1000
	if t.EstimatedMS > math.MaxInt64-estimate {
		return errors.New("estimated time overflow")
	}
	contribution := estimate
	if measuredMS != nil {
		contribution = *measuredMS
	}
	if t.BestAvailableMS() > math.MaxInt64-contribution {
		return errors.New("best available time overflow")
	}
	t.Events++
	t.EstimatedMS += estimate
	if measuredMS != nil {
		t.MeasuredMS += *measuredMS
		t.MeasuredEvents++
	} else if estimate > 0 {
		t.FallbackMS += estimate
		t.FallbackEvents++
	}
	return nil
}
