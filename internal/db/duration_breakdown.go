package db

import "math/big"

type DurationMode string

const (
	DurationEstimated DurationMode = "estimated"
	DurationMeasured  DurationMode = "measured"
	DurationHybrid    DurationMode = "hybrid"
)

func (m DurationMode) Valid() bool {
	return m == DurationEstimated || m == DurationMeasured || m == DurationHybrid
}

// Integer strings preserve precise totals beyond JavaScript's safe integer range.
// A nil total means the scope contains no eligible evidence for that total.
type DurationBreakdown struct {
	Mode             DurationMode `json:"mode"`
	Events           int64        `json:"events"`
	MeasuredEvents   int64        `json:"measured_events"`
	UnmeasuredEvents int64        `json:"unmeasured_events"`
	EstimatedEvents  int64        `json:"estimated_events"`
	FallbackEvents   int64        `json:"fallback_events"`
	MeasuredCoverage *float64     `json:"measured_coverage_percent"`
	MeasuredMS       *string      `json:"measured_ms"`
	EstimatedMS      *string      `json:"estimated_ms"`
	FallbackMS       *string      `json:"fallback_ms"`
	HybridMS         *string      `json:"hybrid_ms"`
	SelectedMS       *string      `json:"selected_ms"`
}

func NewDurationBreakdown(events, measured, estimated, fallback, estimateSeconds, fallbackSeconds int64, measuredMS *big.Int) DurationBreakdown {
	d := DurationBreakdown{
		Events: events, MeasuredEvents: measured, UnmeasuredEvents: events - measured,
		EstimatedEvents: estimated, FallbackEvents: fallback,
	}
	if events > 0 {
		percent := 100 * float64(measured) / float64(events)
		d.MeasuredCoverage = &percent
	}
	scale := big.NewInt(1000)
	est := new(big.Int).Mul(big.NewInt(estimateSeconds), scale)
	fb := new(big.Int).Mul(big.NewInt(fallbackSeconds), scale)
	if estimated > 0 {
		value := est.String()
		d.EstimatedMS = &value
	}
	if measured > 0 {
		value := measuredMS.String()
		d.MeasuredMS = &value
	}
	if fallback > 0 {
		value := fb.String()
		d.FallbackMS = &value
	}
	if measured > 0 || fallback > 0 {
		value := new(big.Int).Add(measuredMS, fb).String()
		d.HybridMS = &value
	}
	d.Select(DurationEstimated)
	return d
}

func (d *DurationBreakdown) Select(mode DurationMode) {
	d.Mode = mode
	switch mode {
	case DurationMeasured:
		d.SelectedMS = d.MeasuredMS
	case DurationHybrid:
		d.SelectedMS = d.HybridMS
	default:
		d.SelectedMS = d.EstimatedMS
	}
}
