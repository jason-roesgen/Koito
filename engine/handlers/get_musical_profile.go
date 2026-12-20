package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func activeProfileSource() string {
	enabled, server, params, folder := cfg.NavidromeMetadataConfig()
	if !enabled {
		return ""
	}
	return metadataSource(server, params, folder)
}

func GetMusicalProfileHandler(store db.MusicalProfileStore) http.HandlerFunc {
	return musicalProfileHandler(store, false)
}

func AnalyticsMusicalProfileHandler(store db.MusicalProfileStore) http.HandlerFunc {
	return musicalProfileHandler(store, true)
}

func musicalProfileHandler(store db.MusicalProfileStore, personal bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var scope db.AnalyticsScope
		if personal {
			var ok bool
			scope, ok = analyticsQueryScope(w, r, "range", "year", "month", "from", "to", "tz", "rank_by", "credit", "section", "category")
			if !ok {
				return
			}
			if raw := r.URL.Query().Get("tz"); raw != "" && cfg.ForceTZ() == nil {
				if _, err := time.LoadLocation(raw); err != nil {
					utils.WriteError(w, "invalid timezone", http.StatusBadRequest)
					return
				}
			}
		}
		loc := parseTZ(r)
		params := r.URL.Query()
		period, err := profilePeriod(params, time.Now().In(loc))
		if err != nil {
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
			return
		}
		metric, credit := params.Get("rank_by"), params.Get("credit")
		if metric == "" {
			metric = "plays"
		}
		if credit == "" {
			credit = "fractional"
		}
		section, category := params.Get("section"), params.Get("category")
		if metric != "plays" && metric != "time" || credit != "fractional" && credit != "full" ||
			section != "" && section != "genres" && section != "moods" && section != "decades" && section != "tempo" ||
			len(category) > 1024 {
			utils.WriteError(w, "invalid profile ranking or category", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		opts := db.ProfileOptions{Period: period, Source: activeProfileSource(),
			Metric: metric, Credit: credit, Dimension: section, Category: category}
		var report *db.MusicalProfile
		if personal {
			report, err = store.GetScopedMusicalProfile(ctx, scope, opts)
		} else {
			report, err = store.GetMusicalProfile(ctx, opts)
		}
		if err != nil {
			logger.FromContext(r.Context()).Err(err).Msg("Failed to generate Musical Profile")
			utils.WriteError(w, "failed to generate Musical Profile", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		if personal {
			utils.WriteJSON(w, http.StatusOK, struct {
				Sources []string `json:"sources"`
				*db.MusicalProfile
			}{scope.Sources(), report})
			return
		}
		utils.WriteJSON(w, http.StatusOK, report)
	}
}

func profilePeriod(q url.Values, now time.Time) (db.ProfilePeriod, error) {
	loc := now.Location()
	p := db.ProfilePeriod{End: now.Truncate(time.Second).Add(time.Second), Timezone: loc}
	parse := func(layout, key string) (time.Time, error) {
		raw := q.Get(key)
		at, err := time.ParseInLocation(layout, raw, loc)
		if err != nil || !strings.EqualFold(at.Format(layout), raw) || at.Year() < 1 || at.Year() > now.Year() {
			return time.Time{}, errors.New("invalid profile calendar date")
		}
		return at, nil
	}
	var end time.Time
	var err error
	switch q.Get("range") {
	case "", "all":
		return p, nil
	case "year":
		p.Start, err = parse("2006", "year")
		end = p.Start.AddDate(1, 0, 0)
	case "month":
		p.Start, err = parse("2006-01", "month")
		end = p.Start.AddDate(0, 1, 0)
	case "custom":
		p.Start, err = parse(time.DateOnly, "from")
		if err == nil {
			end, err = parse(time.DateOnly, "to")
			end = end.AddDate(0, 0, 1)
		}
	default:
		return p, errors.New("invalid profile date range")
	}
	if err != nil {
		return p, err
	}
	if end.Before(p.End) {
		p.End = end
	}
	if !p.Start.Before(p.End) {
		return p, errors.New("profile date range is empty or reversed")
	}
	return p, nil
}
