package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func GetDailyLoopsHandler(store db.DailyLoopStore) http.HandlerFunc {
	return evolutionDailyLoops(store, false)
}

func AnalyticsDailyLoopsHandler(store db.DailyLoopStore) http.HandlerFunc {
	return evolutionDailyLoops(store, true)
}

func evolutionDailyLoops(store db.DailyLoopStore, personal bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		opts := db.DailyLoopOpts{Timezone: parseTZ(r), Page: 1,
			Query: strings.TrimSpace(q.Get("q")), Sort: q.Get("sort"), Order: q.Get("order"),
			From: q.Get("from"), To: q.Get("to")}
		ctx := r.Context()
		if personal {
			scope, ok := requireEvolutionScope(w, r)
			if !ok {
				return
			}
			opts.Scope = &scope
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
		}
		if raw := q.Get("page"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 1 || parsed > 1_000_000 {
				utils.WriteError(w, "invalid page", http.StatusBadRequest)
				return
			}
			opts.Page = parsed
		}
		if utf8.RuneCountInString(opts.Query) > 200 ||
			(opts.Sort != "" && opts.Sort != "plays" && opts.Sort != "date") ||
			(opts.Order != "" && opts.Order != "asc" && opts.Order != "desc") {
			utils.WriteError(w, "invalid daily loop filters", http.StatusBadRequest)
			return
		}
		for _, date := range []string{opts.From, opts.To} {
			if date != "" {
				if parsed, err := time.Parse(time.DateOnly, date); err != nil || parsed.Year() == 0 || parsed.Format(time.DateOnly) != date {
					utils.WriteError(w, "invalid date range", http.StatusBadRequest)
					return
				}
			}
		}
		if opts.From != "" && opts.To != "" && opts.From > opts.To {
			utils.WriteError(w, "invalid date range", http.StatusBadRequest)
			return
		}
		result, err := store.GetDailyLoops(ctx, opts)
		if err != nil {
			logger.FromContext(r.Context()).Err(err).Msg("Failed to retrieve daily loops")
			utils.WriteError(w, "failed to retrieve daily loops", http.StatusInternalServerError)
			return
		}
		if opts.Scope != nil {
			utils.WriteJSON(w, http.StatusOK, struct {
				*db.DailyLoopPage
				Sources []string `json:"sources"`
			}{result, opts.Scope.Sources()})
			return
		}
		utils.WriteJSON(w, http.StatusOK, result)
	}
}
