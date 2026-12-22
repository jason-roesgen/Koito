package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/gabehf/koito/internal/utils"
)

func SpotifyAccountsHandler(store db.SpotifyHistoryPreviewStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		user := middleware.GetUserFromContext(r.Context())
		if user == nil {
			utils.WriteError(w, "session required", http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			accounts, err := store.ListSpotifyAccounts(r.Context(), user.ID)
			if err != nil {
				utils.WriteError(w, "could not load Spotify account scopes", http.StatusInternalServerError)
				return
			}
			utils.WriteJSON(w, http.StatusOK, accounts)
			return
		}
		if r.Header.Get("X-Koito-Spotify-Preview") != "1" {
			utils.WriteError(w, "preview header required", http.StatusBadRequest)
			return
		}
		var input struct {
			Label string `json:"label"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
			utils.WriteError(w, "expected a Spotify account label", http.StatusBadRequest)
			return
		}
		account, err := store.CreateSpotifyAccount(r.Context(), user.ID, input.Label)
		switch {
		case err == nil:
			utils.WriteJSON(w, http.StatusCreated, account)
		case errors.Is(err, spotifyhistory.ErrAccountLabel):
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, spotifyhistory.ErrAccountLimit):
			utils.WriteError(w, err.Error(), http.StatusConflict)
		default:
			utils.WriteError(w, "could not save Spotify account scope", http.StatusInternalServerError)
		}
	}
}
