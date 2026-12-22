package db

import (
	"context"
	"time"
)

const PersonalChartDepth = 100

type PersonalChartOptions struct {
	Scope                                   *AnalyticsScope
	Duration                                DurationMode
	Kind, Frequency, Metric, View, Movement string
	Location                                *time.Location
	Now, At, From, To                       time.Time // At, From and To are local dates represented in UTC.
	Entity                                  int32
	Page, Limit                             int
}

type PersonalChartStore interface {
	GetPersonalCharts(context.Context, PersonalChartOptions) (*PersonalCharts, error)
}

// ChartDate represents a calendar date without an offset or time of day.
func ChartDate(at time.Time) time.Time {
	y, m, d := at.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func ChartPeriod(date time.Time, frequency string) time.Time {
	switch frequency {
	case "weekly":
		return date.AddDate(0, 0, -(int(date.Weekday())+6)%7)
	case "monthly":
		return date.AddDate(0, 0, 1-date.Day())
	default:
		return time.Date(date.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	}
}

func StepChartPeriod(date time.Time, frequency string, step int) time.Time {
	switch frequency {
	case "weekly":
		return date.AddDate(0, 0, 7*step)
	case "monthly":
		return date.AddDate(0, step, 0)
	default:
		return date.AddDate(step, 0, 0)
	}
}

// ChartBoundary finds the first instant of a civil day, including zones where
// a DST transition skips or repeats midnight.
func ChartBoundary(date time.Time, loc *time.Location) time.Time {
	y, m, d := date.Date()
	at := time.Date(y, m, d, 0, 0, 0, 0, loc)
	if ChartDate(at).Equal(date) && ChartDate(at.Add(-time.Second)).Before(date) {
		return at
	}
	lo, hi := date.Add(-36*time.Hour).Unix(), date.Add(36*time.Hour).Unix()
	for lo < hi {
		mid := lo + (hi-lo)/2
		if ChartDate(time.Unix(mid, 0).In(loc)).Before(date) {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return time.Unix(lo, 0).In(loc)
}

type PersonalChartRow struct {
	WrappedChartEntry
	Duration *DurationBreakdown `json:"duration,omitempty"`
	Rank     int                `json:"rank"`
	Previous int                `json:"previous,omitempty"`
	Movement string             `json:"movement"`
	Peak     int                `json:"peak"`
	Periods  int                `json:"periods"`
}

type PersonalChartFrame struct {
	Start       string             `json:"start"`
	End         string             `json:"end_exclusive"`
	Provisional bool               `json:"provisional"`
	Rows        []PersonalChartRow `json:"rows"`
	Exits       []PersonalChartRow `json:"exits,omitempty"`
	Reign       int                `json:"reign,omitempty"`
}

type ChartPosition struct {
	Period string `json:"period"`
	Rank   int    `json:"rank"`
}

type ChartCareer struct {
	ProvisionalAppearance bool           `json:"provisional_appearance,omitempty"`
	Debut                 *ChartPosition `json:"debut,omitempty"`
	Peak                  *ChartPosition `json:"peak,omitempty"`
	Latest                *ChartPosition `json:"latest,omitempty"`
	FirstNumberOne        string         `json:"first_number_one,omitempty"`
	Periods               int            `json:"periods"`
	CurrentRun            int            `json:"current_run"`
	LongestRun            int            `json:"longest_run"`
	NumberOnes            int            `json:"number_ones"`
	CurrentReign          int            `json:"current_reign"`
	LongestReign          int            `json:"longest_reign"`
	Reentries             int            `json:"reentries"`
}

type ChartRecord struct {
	Kind     string `json:"kind"`
	ID       int32  `json:"id"`
	Value    int    `json:"value"`
	Period   string `json:"period"`
	From     string `json:"from,omitempty"`
	Rank     int    `json:"rank,omitempty"`
	Previous int    `json:"previous,omitempty"`
}

type PersonalChartEntity struct {
	WrappedChartEntity
	Credit string `json:"credit,omitempty"`
}

type PersonalChartHighlights struct {
	Leader    *PersonalChartRow `json:"leader,omitempty"`
	Climb     *PersonalChartRow `json:"climb,omitempty"`
	Fall      *PersonalChartRow `json:"fall,omitempty"`
	Debut     *PersonalChartRow `json:"debut,omitempty"`
	Return    *PersonalChartRow `json:"return,omitempty"`
	New       int               `json:"new"`
	Returning int               `json:"returning"`
	Exited    int               `json:"exited"`
}

type PersonalCharts struct {
	Sources     *[]string                     `json:"sources,omitempty"`
	Duration    DurationMode                  `json:"duration_mode,omitempty"`
	Highlights  *PersonalChartHighlights      `json:"highlights,omitempty"`
	Methodology int                           `json:"methodology_revision"`
	Timezone    string                        `json:"timezone"`
	AsOf        time.Time                     `json:"as_of"`
	First       string                        `json:"first,omitempty"`
	Current     string                        `json:"current"`
	Page        int                           `json:"page"`
	Total       int                           `json:"total"`
	Frames      []PersonalChartFrame          `json:"frames"`
	Records     []ChartRecord                 `json:"records,omitempty"`
	Career      *ChartCareer                  `json:"career,omitempty"`
	Catalog     map[int32]PersonalChartEntity `json:"catalog"`
}
