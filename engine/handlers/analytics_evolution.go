package handlers

import (
	"net/http"
	"net/url"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/utils"
)

func requireEvolutionScope(w http.ResponseWriter, r *http.Request) (db.AnalyticsScope, bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	user := middleware.GetUserFromContext(r.Context())
	if user == nil {
		utils.WriteError(w, "session required", http.StatusUnauthorized)
		return db.AnalyticsScope{}, false
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err == nil {
		for key, values := range q {
			switch key {
			case "source":
				continue
			case "q", "sort", "order", "page", "from", "to", "tz":
				if len(values) == 1 {
					continue
				}
			}
			utils.WriteError(w, "invalid evolution filters", http.StatusBadRequest)
			return db.AnalyticsScope{}, false
		}
		scope, err := db.NewAnalyticsScope(user.ID, q["source"])
		if err == nil {
			return scope, true
		}
	}
	utils.WriteError(w, "invalid evolution filters", http.StatusBadRequest)
	return db.AnalyticsScope{}, false
}
