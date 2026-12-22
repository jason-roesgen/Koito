package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

type analyticsReportOptions struct {
	history  db.AnalyticsHistoryOptions
	rankings db.AnalyticsRankingOptions
	duration db.DurationMode
	step     string
}

func AnalyticsTrendsHandler(store db.AnalyticsStore) http.HandlerFunc {
	return analyticsHandler(func(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe, opts analyticsReportOptions) (db.AnalyticsTrends, error) {
		result, err := store.GetAnalyticsTrends(ctx, scope, tf, opts.step)
		if err == nil {
			result.Duration.Select(opts.duration)
			for i := range result.Buckets {
				result.Buckets[i].Duration.Select(opts.duration)
			}
		}
		return result, err
	}, "trends")
}

func AnalyticsEntityHandler(store db.AnalyticsStore) http.HandlerFunc {
	return analyticsHandler(func(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe, opts analyticsReportOptions) (db.AnalyticsEntityReport, error) {
		result, err := store.GetAnalyticsEntity(ctx, scope, tf)
		result.Duration.Select(opts.duration)
		return result, err
	}, "entity")
}

func AnalyticsOverviewHandler(store db.AnalyticsStore) http.HandlerFunc {
	return analyticsHandler(func(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe, opts analyticsReportOptions) (db.AnalyticsOverview, error) {
		result, err := store.GetAnalyticsOverview(ctx, scope, tf)
		result.Duration.Select(opts.duration)
		return result, err
	}, "overview")
}

func AnalyticsHourlyHandler(store db.AnalyticsStore) http.HandlerFunc {
	return analyticsHandler(func(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe, opts analyticsReportOptions) (db.AnalyticsHourly, error) {
		result, err := store.GetAnalyticsHourly(ctx, scope, tf)
		if err != nil {
			return result, err
		}
		for i := range result.Hours {
			result.Hours[i].Duration.Select(opts.duration)
		}
		return result, nil
	}, "hourly")
}

func AnalyticsRankingsHandler(store db.AnalyticsStore) http.HandlerFunc {
	return analyticsHandler(func(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe, opts analyticsReportOptions) (db.AnalyticsRankings, error) {
		opts.rankings.Timeframe, opts.rankings.Duration = tf, opts.duration
		return store.GetAnalyticsRankings(ctx, scope, opts.rankings)
	}, "rankings")
}

func AnalyticsActivityHandler(store db.AnalyticsStore) http.HandlerFunc {
	return analyticsHandler(func(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe, _ analyticsReportOptions) (db.AnalyticsActivity, error) {
		return store.GetAnalyticsActivity(ctx, scope, tf)
	}, "activity")
}

func AnalyticsHistoryHandler(store db.AnalyticsStore) http.HandlerFunc {
	return analyticsHandler(func(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe, opts analyticsReportOptions) (db.AnalyticsHistory, error) {
		opts.history.Timeframe = tf
		return store.GetAnalyticsHistory(ctx, scope, opts.history)
	}, "history")
}

func analyticsQueryScope(w http.ResponseWriter, r *http.Request, allowed ...string) (db.AnalyticsScope, bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	user := middleware.GetUserFromContext(r.Context())
	if user == nil {
		utils.WriteError(w, "session required", http.StatusUnauthorized)
		return db.AnalyticsScope{}, false
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err == nil {
		for key, values := range query {
			if key != "source" && (!slices.Contains(allowed, key) || len(values) != 1) {
				utils.WriteError(w, "invalid analytics filters", http.StatusBadRequest)
				return db.AnalyticsScope{}, false
			}
		}
		scope, err := db.NewAnalyticsScope(user.ID, query["source"])
		if err == nil {
			return scope, true
		}
	}
	utils.WriteError(w, "invalid analytics filters", http.StatusBadRequest)
	return db.AnalyticsScope{}, false
}

func analyticsHandler[T any](load func(context.Context, db.AnalyticsScope, db.Timeframe, analyticsReportOptions) (T, error), report string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		user := middleware.GetUserFromContext(r.Context())
		if user == nil {
			utils.WriteError(w, "session required", http.StatusUnauthorized)
			return
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			utils.WriteError(w, "invalid analytics query", http.StatusBadRequest)
			return
		}
		scope, err := db.NewAnalyticsScope(user.ID, q["source"])
		if err != nil {
			utils.WriteError(w, "invalid analytics source", http.StatusBadRequest)
			return
		}
		opts := analyticsReportOptions{duration: db.DurationEstimated}
		valid := true
		if report == "history" {
			opts.history, valid = analyticsHistoryOptions(q)
		}
		if report == "rankings" {
			opts.rankings, valid = analyticsRankingOptions(q)
		}
		if report == "entity" || report == "activity" || report == "rankings" {
			var err error
			scope, err = analyticsEntityScope(scope, q, report == "entity")
			valid = valid && err == nil
		}
		ytd := false
		if report == "trends" {
			opts.step = "month"
			if q.Has("step") {
				opts.step = q.Get("step")
				valid = valid && len(q["step"]) == 1 && (opts.step == "day" || opts.step == "week" || opts.step == "month" || opts.step == "year")
				q.Del("step")
			}
			ytd = q.Get("period") == "ytd"
			if ytd {
				valid = valid && len(q["period"]) == 1 && !q.Has("year") && !q.Has("month") && !q.Has("week") && !q.Has("from") && !q.Has("to")
				q.Del("period")
			}
		}
		if (report == "trends" || report == "overview" || report == "hourly" || report == "rankings" || report == "entity") && q.Has("duration_mode") {
			opts.duration = db.DurationMode(q.Get("duration_mode"))
			valid = valid && len(q["duration_mode"]) == 1 && opts.duration.Valid()
			q.Del("duration_mode")
		}
		tf, ok := analyticsTimeframe(q, parseTZ(r))
		if !valid || !ok {
			utils.WriteError(w, "invalid analytics filters", http.StatusBadRequest)
			return
		}
		if ytd {
			now := time.Now().In(tf.Timezone)
			tf.From = analyticsCivilStart(time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC), tf.Timezone)
			tf.To, tf.ExplicitRange = now, true
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		result, err := load(ctx, scope, tf, opts)
		if err != nil {
			switch {
			case errors.Is(ctx.Err(), context.DeadlineExceeded):
				utils.WriteError(w, "analytics timed out", http.StatusServiceUnavailable)
			case ctx.Err() == nil:
				logger.FromContext(ctx).Err(err).Msg("could not load analytics")
				utils.WriteError(w, "could not load analytics", http.StatusInternalServerError)
			}
			return
		}
		utils.WriteJSON(w, http.StatusOK, result)
	}
}

func analyticsEntityScope(scope db.AnalyticsScope, q url.Values, required bool) (db.AnalyticsScope, error) {
	var entity db.AnalyticsEntity
	for _, kind := range []string{"track", "album", "artist"} {
		key := kind + "_id"
		if !q.Has(key) {
			continue
		}
		id, err := strconv.ParseInt(q.Get(key), 10, 32)
		if entity.ID != 0 || len(q[key]) != 1 || err != nil || id <= 0 {
			return scope, db.ErrAnalyticsScope
		}
		entity = db.AnalyticsEntity{Kind: kind, ID: int32(id)}
		q.Del(key)
	}
	if entity.ID == 0 && !required {
		return scope, nil
	}
	return scope.WithEntity(entity)
}

func analyticsRankingOptions(q url.Values) (db.AnalyticsRankingOptions, bool) {
	opts := db.AnalyticsRankingOptions{RankBy: "plays", Page: 1, Limit: 10}
	for _, key := range []string{"kind", "rank_by", "page", "limit"} {
		if !q.Has(key) {
			continue
		}
		value := q.Get(key)
		if len(q[key]) != 1 {
			return opts, false
		}
		switch key {
		case "kind":
			switch value {
			case "tracks", "albums", "artists", "tracks,albums":
				opts.Kind = value
			default:
				return opts, false
			}
		case "rank_by":
			if value != "plays" && value != "time" {
				return opts, false
			}
			opts.RankBy = value
		case "page", "limit":
			number, err := strconv.ParseInt(value, 10, 32)
			if err != nil || number < 1 {
				return opts, false
			}
			if key == "page" {
				opts.Page = int(number)
			} else {
				opts.Limit = int(number)
			}
		}
		q.Del(key)
	}
	return opts, opts.Limit <= 100
}

// Remove history-only controls before checking the shared timeframe.
func analyticsHistoryOptions(q url.Values) (db.AnalyticsHistoryOptions, bool) {
	opts := db.AnalyticsHistoryOptions{GetItemsOpts: db.GetItemsOpts{Page: 1, Limit: 100}}
	for key, target := range map[string]*int{"page": &opts.Page, "limit": &opts.Limit, "artist_id": &opts.ArtistID, "album_id": &opts.AlbumID, "track_id": &opts.TrackID} {
		if !q.Has(key) {
			continue
		}
		value, err := strconv.ParseInt(q.Get(key), 10, 32)
		if len(q[key]) != 1 || err != nil || value < 1 {
			return opts, false
		}
		*target = int(value)
		q.Del(key)
	}
	if q.Has("order") {
		if len(q["order"]) != 1 || (q.Get("order") != "asc" && q.Get("order") != "desc") {
			return opts, false
		}
		opts.OldestFirst = q.Get("order") == "asc"
		q.Del("order")
	}
	return opts, opts.Limit <= 500
}

func AnalyticsPreferenceKeyHandler(store db.AnalyticsStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		user := middleware.GetUserFromContext(r.Context())
		if user == nil {
			utils.WriteError(w, "session required", http.StatusUnauthorized)
			return
		}
		key, err := store.GetAnalyticsPreferenceKey(r.Context(), user.ID)
		if err != nil {
			logger.FromContext(r.Context()).Err(err).Msg("could not load analytics preference key")
			utils.WriteError(w, "could not load analytics preferences", http.StatusInternalServerError)
			return
		}
		utils.WriteJSON(w, http.StatusOK, map[string]string{"key": key})
	}
}

func analyticsTimeframe(q url.Values, loc *time.Location) (db.Timeframe, bool) {
	tf := db.Timeframe{Timezone: loc, Period: db.PeriodAllTime}
	for key, values := range q {
		switch key {
		case "source":
			continue
		case "period", "from", "to", "tz", "year", "month", "week":
			if len(values) != 1 {
				return tf, false
			}
		default:
			return tf, false
		}
	}
	if q.Has("period") {
		tf.Period = db.Period(q.Get("period"))
		switch tf.Period {
		case db.PeriodAllTime, db.PeriodDay, db.PeriodWeek, db.PeriodMonth, db.PeriodYear:
		default:
			return tf, false
		}
	}
	for key, field := range map[string]*int{"year": &tf.Year, "month": &tf.Month, "week": &tf.Week} {
		if q.Has(key) {
			value, err := strconv.Atoi(q.Get(key))
			if err != nil || value < 1 {
				return tf, false
			}
			*field = value
		}
	}
	calendar := tf.Year != 0 || tf.Week != 0 || tf.Month != 0
	if calendar && (tf.Year == 0 || tf.Year > 9998 || tf.Week > 53 || tf.Month > 12 ||
		(tf.Week != 0 && tf.Month != 0) || q.Has("period") || q.Has("from") || q.Has("to")) {
		return tf, false
	}
	if q.Has("from") || q.Has("to") {
		from, errFrom := strconv.ParseInt(q.Get("from"), 10, 64)
		to, errTo := strconv.ParseInt(q.Get("to"), 10, 64)
		if errFrom != nil || errTo != nil || from > to || from < -62135596800 || to > 253402300799 || q.Has("period") {
			return tf, false
		}
		tf.From, tf.To, tf.ExplicitRange = time.Unix(from, 0), time.Unix(to, 0), true
	}
	if calendar {
		_, lastISOWeek := time.Date(tf.Year, time.December, 28, 0, 0, 0, 0, time.UTC).ISOWeek()
		if tf.Week > lastISOWeek {
			return tf, false
		}
		civil := tf
		civil.Timezone = time.UTC
		first, last := db.TimeframeToTimeRange(civil)
		tf.From = analyticsCivilStart(first, loc)
		tf.To = analyticsCivilStart(last.Add(time.Second), loc).Add(-time.Second)
		tf.ExplicitRange = true
	}
	return tf, true
}

// Map a UTC civil-date label to the earliest instant on or after that
// local date. In some zones a DST transition skips local midnight.
func analyticsCivilStart(day time.Time, loc *time.Location) time.Time {
	year, month, date := day.Date()
	nominal := time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
	const radius = 2 * 86400
	low := nominal.Unix() - radius
	offset := sort.Search(2*radius, func(i int) bool {
		local := time.Unix(low+int64(i), 0).In(loc)
		y, m, d := local.Date()
		return !time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Before(nominal)
	})
	return time.Unix(low+int64(offset), 0).In(loc)
}
