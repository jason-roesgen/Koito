package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/navidrome"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const previewTTL = 10 * time.Minute

type metadataPreview struct {
	ID       string
	UserID   int32
	Expires  time.Time
	Snapshot db.MetadataSnapshot
}

func NavidromeMetadataRoutes(r chi.Router, store db.NavidromeMetadataStore) {
	r.Mount("/navidrome-metadata", metadataRouter(store, cfg.NavidromeMetadataConfig))
}

func metadataRouter(store db.NavidromeMetadataStore, config func() (bool, string, string, string)) chi.Router {
	r := chi.NewRouter()
	var state sync.Mutex
	var pending *metadataPreview
	busy := make(chan struct{}, 1)

	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			user := middleware.GetUserFromContext(req.Context())
			if user == nil || user.Role != models.UserRoleAdmin {
				utils.WriteError(w, "administrator session required", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, req)
		})
	})
	r.Get("/", func(w http.ResponseWriter, req *http.Request) {
		enabled, server, params, folder := config()
		var report json.RawMessage
		if enabled {
			saved, err := store.GetMetadataReport(req.Context(), metadataSource(server, params, folder))
			if err != nil {
				utils.WriteError(w, "could not read the saved metadata report", http.StatusInternalServerError)
				return
			}
			if saved != "" {
				report = json.RawMessage(saved)
			}
		}
		utils.WriteJSON(w, http.StatusOK, struct {
			Enabled bool            `json:"enabled"`
			Report  json.RawMessage `json:"report"`
		}{enabled, report})
	})

	withSync := func(action http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, req *http.Request) {
			select {
			case busy <- struct{}{}:
				defer func() { <-busy }()
			default:
				utils.WriteError(w, "a metadata operation is already running", http.StatusConflict)
				return
			}
			action(w, req)
		}
	}
	r.Post("/preview", withSync(func(w http.ResponseWriter, req *http.Request) {
		enabled, server, params, folder := config()
		if !enabled {
			utils.WriteError(w, "Navidrome metadata synchronization is disabled", http.StatusNotFound)
			return
		}
		state.Lock()
		pending = nil
		state.Unlock()
		ctx, cancel := context.WithTimeout(req.Context(), 90*time.Second)
		defer cancel()
		source := metadataSource(server, params, folder)
		inventory, err := navidrome.Fetch(ctx, func(ctx context.Context, query url.Values) ([]byte, error) {
			return readMetadataPage(ctx, server, params, query)
		}, folder)
		if err != nil {
			utils.WriteError(w, err.Error(), http.StatusBadGateway)
			return
		}
		catalog, err := store.LoadMetadataCatalog(ctx, source)
		if err != nil {
			utils.WriteError(w, "could not read Koito catalog and listening totals", http.StatusInternalServerError)
			return
		}
		if len(inventory.Songs) == 0 && len(catalog.Previous) > 0 {
			utils.WriteError(w, "Navidrome returned no songs for a previously matched library. Check the account and library scope.", http.StatusConflict)
			return
		}
		now := time.Now()
		snapshot, report := inventory.Plan(source, catalog, now)
		if ctx.Err() != nil {
			utils.WriteError(w, "metadata preview timed out", http.StatusGatewayTimeout)
			return
		}
		preview := &metadataPreview{uuid.NewString(), middleware.GetUserFromContext(req.Context()).ID, now.Add(previewTTL), snapshot}
		state.Lock()
		pending = preview
		state.Unlock()
		id := preview.ID
		time.AfterFunc(previewTTL, func() {
			state.Lock()
			defer state.Unlock()
			if pending != nil && pending.ID == id {
				pending = nil
			}
		})
		utils.WriteJSON(w, http.StatusOK, struct {
			ID      string           `json:"preview_id"`
			Expires time.Time        `json:"expires_at"`
			Report  navidrome.Report `json:"report"`
		}{preview.ID, preview.Expires, report})
	}))
	r.Post("/apply/{id}", withSync(func(w http.ResponseWriter, req *http.Request) {
		enabled, server, params, folder := config()
		user := middleware.GetUserFromContext(req.Context())
		state.Lock()
		preview := pending
		state.Unlock()
		if !enabled || preview == nil || preview.ID != chi.URLParam(req, "id") || preview.UserID != user.ID ||
			time.Now().After(preview.Expires) || preview.Snapshot.Source != metadataSource(server, params, folder) {
			utils.WriteError(w, "run a new metadata preview before applying", http.StatusConflict)
			return
		}
		ctx, cancel := context.WithTimeout(req.Context(), 30*time.Second)
		defer cancel()
		if err := store.SaveMetadataSnapshot(ctx, preview.Snapshot); errors.Is(err, db.ErrMetadataCatalogChanged) {
			utils.WriteError(w, err.Error(), http.StatusConflict)
			return
		} else if err != nil {
			utils.WriteError(w, "could not save the metadata snapshot", http.StatusInternalServerError)
			return
		}
		state.Lock()
		pending = nil
		state.Unlock()
		utils.WriteJSON(w, http.StatusOK, json.RawMessage(preview.Snapshot.Report))
	}))
	return r
}

func metadataSource(server, params, folder string) string {
	query, _ := url.ParseQuery(params)
	// Credentials can rotate without changing the source. Keep only a scoped
	// fingerprint and never store the actual endpoint or account name.
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimRight(server, "/")+"\x00"+query.Get("u")+"\x00"+folder)))
}

func readMetadataPage(ctx context.Context, server, params string, query url.Values) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := subsonicRequest(ctx, server, params, "search3", query, "koito-metadata", "Koito Navidrome Metadata")
	if err != nil {
		return nil, errors.New("invalid Navidrome connection configuration")
	}
	resp, err := soundtrackHTTP.Do(req)
	if err != nil {
		return nil, errors.New("Navidrome could not be reached or timed out")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("Navidrome rejected the metadata request")
	}
	const limit = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit {
		return nil, errors.New("invalid or oversized Navidrome response")
	}
	return body, nil
}
