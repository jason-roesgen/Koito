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

func GetRepeatSessionsHandler(store db.RepeatSessionStore) http.HandlerFunc {
	return evolutionRepeatSessions(store, false)
}

func AnalyticsRepeatSessionsHandler(store db.RepeatSessionStore) http.HandlerFunc {
	return evolutionRepeatSessions(store, true)
}

func evolutionRepeatSessions(store db.RepeatSessionStore, personal bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query()
		opts := db.RepeatSessionOpts{
			Query: strings.TrimSpace(p.Get("q")), Sort: p.Get("sort"), Order: p.Get("order"), Page: 1,
		}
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
		if page := p.Get("page"); page != "" {
			n, err := strconv.Atoi(page)
			if err != nil || n < 1 || n > 1_000_000 {
				utils.WriteError(w, "invalid page", http.StatusBadRequest)
				return
			}
			opts.Page = n
		}
		if utf8.RuneCountInString(opts.Query) > 200 ||
			(opts.Sort != "" && opts.Sort != "plays" && opts.Sort != "date" && opts.Sort != "time") ||
			(opts.Order != "" && opts.Order != "asc" && opts.Order != "desc") {
			utils.WriteError(w, "invalid repeat session filters", http.StatusBadRequest)
			return
		}
		for _, bound := range []struct {
			name string
			dest **int64
		}{{"from", &opts.From}, {"to", &opts.To}} {
			if raw := p.Get(bound.name); raw != "" {
				value, err := strconv.ParseInt(raw, 10, 64)
				if personal {
					date, dateErr := time.Parse(time.DateOnly, raw)
					err = dateErr
					if err == nil && (date.Year() < 1 || date.Format(time.DateOnly) != raw) {
						utils.WriteError(w, "invalid date range", http.StatusBadRequest)
						return
					}
					if bound.name == "to" {
						date = date.AddDate(0, 0, 1)
					}
					value = analyticsCivilStart(date, parseTZ(r)).Unix()
				}
				if err != nil {
					utils.WriteError(w, "invalid date range", http.StatusBadRequest)
					return
				}
				*bound.dest = &value
			}
		}
		if opts.From != nil && opts.To != nil {
			reversed := *opts.From >= *opts.To
			if personal {
				// A skipped civil day can have equal resolved boundaries.
				// Keep that range empty and reject only reversed date labels.
				reversed = p.Get("from") > p.Get("to")
			}
			if reversed {
				utils.WriteError(w, "invalid date range", http.StatusBadRequest)
				return
			}
		}

		result, err := store.GetRepeatSessions(ctx, opts)
		if err != nil {
			logger.FromContext(r.Context()).Err(err).Msg("Failed to retrieve repeat sessions")
			utils.WriteError(w, "failed to retrieve repeat sessions", http.StatusInternalServerError)
			return
		}
		if opts.Scope != nil {
			utils.WriteJSON(w, http.StatusOK, struct {
				*db.RepeatSessionPage
				Sources []string `json:"sources"`
			}{result, opts.Scope.Sources()})
			return
		}
		utils.WriteJSON(w, http.StatusOK, result)
	}
}
