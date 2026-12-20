package handlers

import (
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
	"github.com/google/uuid"
)

type WrappedPremiere struct {
	settings        cfg.WrappedPremiereConfig
	users           db.UserStore
	now             func() time.Time
	mu              sync.Mutex
	overrideSession uuid.UUID
	overrideYear    int
}

func NewWrappedPremiere(settings cfg.WrappedPremiereConfig, users db.UserStore, now func() time.Time) *WrappedPremiere {
	return &WrappedPremiere{settings: settings, users: users, now: now}
}

type premiereStatus struct {
	Year        int        `json:"year"`
	ServerTime  time.Time  `json:"server_time"`
	UnlockAt    *time.Time `json:"unlock_at,omitempty"`
	Timezone    string     `json:"timezone,omitempty"`
	Locked      bool       `json:"locked"`
	CanOverride bool       `json:"can_override"`
}

// Resolve a recurring wall time against actual timezone intervals. A skipped
// wall time advances to the transition, and repeated times use the later one.
func premiereInstant(year int, settings cfg.WrappedPremiereConfig) time.Time {
	_, month, day := settings.WallTime.Date()
	hour, minute, _ := settings.WallTime.Clock()
	wall := time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
	limit := wall.Add(36 * time.Hour)
	var resolved time.Time
	for at := wall.Add(-36 * time.Hour); at.Before(limit); {
		local := at.In(settings.Zone)
		_, offset := local.Zone()
		start, end := local.ZoneBounds()
		candidate := wall.Add(-time.Duration(offset) * time.Second)
		switch {
		case (start.IsZero() || !candidate.Before(start)) && (end.IsZero() || candidate.Before(end)):
			resolved = candidate
		case resolved.IsZero() && !start.IsZero() && candidate.Before(start):
			resolved = start
		}
		if end.IsZero() {
			break
		}
		at = end
	}
	return resolved.In(settings.Zone)
}

func (p *WrappedPremiere) adminSession(r *http.Request) uuid.UUID {
	cookie, err := r.Cookie("koito_session")
	if err != nil {
		return uuid.Nil
	}
	id, err := uuid.Parse(cookie.Value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil
	}
	user, err := p.users.GetUserBySession(r.Context(), id)
	if err != nil || user == nil || user.Role != models.UserRoleAdmin {
		return uuid.Nil
	}
	return id
}

func (p *WrappedPremiere) status(r *http.Request, includeOverride bool) premiereStatus {
	now := time.Now()
	if p != nil {
		now = p.now()
	}
	state := premiereStatus{Year: now.In(parseTZ(r)).Year(), ServerTime: now.UTC()}
	if p == nil || p.settings.Zone == nil {
		return state
	}
	state.Year = now.In(p.settings.Zone).Year()
	state.Timezone = p.settings.Zone.String()
	unlock := premiereInstant(state.Year, p.settings)
	state.UnlockAt = &unlock
	state.Locked = now.Before(unlock)
	if !state.Locked {
		return state
	}
	p.mu.Lock()
	active := p.overrideYear == state.Year && p.overrideSession != uuid.Nil
	id := p.overrideSession
	p.mu.Unlock()
	if active || includeOverride {
		session := p.adminSession(r)
		state.Locked = !active || session != id
		state.CanOverride = state.Locked && session != uuid.Nil
	}
	return state
}

func (p *WrappedPremiere) Status(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	utils.WriteJSON(w, http.StatusOK, p.status(r, true))
}

func (p *WrappedPremiere) Override(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	session := p.adminSession(r)
	if session == uuid.Nil {
		utils.WriteError(w, "Only an administrator session can open Wrapped early.", http.StatusForbidden)
		return
	}
	var body struct {
		Year    int  `json:"year"`
		Confirm bool `json:"confirm_spoilers"`
	}
	if !readWrappedArchiveBody(w, r, &body) {
		return
	}
	state := p.status(r, false)
	if body.Year != state.Year || !body.Confirm || state.UnlockAt == nil || !state.ServerTime.Before(*state.UnlockAt) {
		utils.WriteError(w, "Confirm spoilers for the currently locked premiere year.", http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	p.overrideSession, p.overrideYear = session, state.Year
	p.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s premiereStatus) block(w http.ResponseWriter, year int) bool {
	if !s.Locked || year < s.Year {
		return false
	}
	w.Header().Set("Cache-Control", "private, no-store")
	utils.WriteJSON(w, http.StatusLocked, struct {
		Error    string         `json:"error"`
		Premiere premiereStatus `json:"premiere"`
	}{"Wrapped premiere is still locked.", s})
	return true
}

func (s premiereStatus) filterEditions(editions []db.WrappedEdition) []db.WrappedEdition {
	if s.Locked {
		return slices.DeleteFunc(editions, func(e db.WrappedEdition) bool { return e.Year >= s.Year })
	}
	return editions
}

// Older recaps can contain newer years in Time Machine. Remove those rows and
// catalog cards referenced exclusively by them from the served copy.
func (s premiereStatus) maskMemories(m *db.WrappedMemories) bool {
	if !s.Locked || !slices.ContainsFunc(m.Years, func(y db.WrappedMemoryYear) bool { return y.Year >= s.Year }) {
		return false
	}
	m.Years = slices.DeleteFunc(m.Years, func(y db.WrappedMemoryYear) bool { return y.Year >= s.Year })
	tracks, artists, albums := map[int32]bool{}, map[int32]bool{}, map[int32]bool{}
	add := func(ids map[int32]bool, row *db.WrappedChartEntry) {
		if row != nil {
			ids[row.ID] = true
		}
	}
	for _, year := range m.Years {
		add(tracks, year.TopTrack)
		add(artists, year.TopArtist)
		add(albums, year.TopAlbum)
	}
	for _, entries := range [][]db.WrappedEncounter{m.FavoriteTracks, m.FirstRecordedTracks} {
		for _, row := range entries {
			tracks[row.ID] = true
		}
	}
	for _, entries := range [][]db.WrappedEncounter{m.FavoriteArtists, m.FirstRecordedArtists} {
		for _, row := range entries {
			artists[row.ID] = true
		}
	}
	for _, entries := range [][]db.WrappedMemoryFavorite{m.Evergreens, m.InRotation, m.Forgotten, m.Rediscovered} {
		for _, row := range entries {
			tracks[row.ID] = true
		}
	}
	for _, card := range m.ArtistCards {
		add(tracks, card.FavoriteTrack)
		artists[card.ArtistID] = true
	}
	if c := m.Comparison; c != nil {
		for _, ids := range [][]int32{c.Selected.TopTracks, c.Previous.TopTracks, c.SharedTracks} {
			for _, id := range ids {
				tracks[id] = true
			}
		}
		for _, ids := range [][]int32{c.Selected.TopArtists, c.Previous.TopArtists, c.SharedArtists} {
			for _, id := range ids {
				artists[id] = true
			}
		}
	}
	for id := range m.TrackCatalog {
		if !tracks[id] {
			delete(m.TrackCatalog, id)
		}
	}
	for id := range m.ArtistCatalog {
		if !artists[id] {
			delete(m.ArtistCatalog, id)
		}
	}
	for id := range m.AlbumCatalog {
		if !albums[id] {
			delete(m.AlbumCatalog, id)
		}
	}
	return true
}

func (s premiereStatus) maskSnapshot(archive *db.WrappedEditionDetail) error {
	if !s.Locked {
		return nil
	}
	var snapshot, report map[string]json.RawMessage
	if err := json.Unmarshal(archive.Snapshot, &snapshot); err != nil {
		return err
	}
	if err := json.Unmarshal(snapshot["report"], &report); err != nil {
		return err
	}
	rawMemories := report["memories"]
	if len(rawMemories) == 0 {
		return nil
	}
	var memories db.WrappedMemories
	if err := json.Unmarshal(rawMemories, &memories); err != nil {
		return err
	}
	if !s.maskMemories(&memories) {
		return nil
	}
	var servedMemories map[string]json.RawMessage
	if err := json.Unmarshal(rawMemories, &servedMemories); err != nil {
		return err
	}
	for key, field := range map[string]any{
		"years": memories.Years, "track_catalog": memories.TrackCatalog,
		"artist_catalog": memories.ArtistCatalog, "album_catalog": memories.AlbumCatalog,
	} {
		encoded, err := json.Marshal(field)
		if err != nil {
			return err
		}
		servedMemories[key] = encoded
	}
	var err error
	report["memories"], err = json.Marshal(servedMemories)
	if err != nil {
		return err
	}
	snapshot["report"], err = json.Marshal(report)
	if err != nil {
		return err
	}
	archive.Snapshot, err = json.Marshal(snapshot)
	return err
}

func (p *WrappedPremiere) GuardSoundtrack(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state := p.status(r, false)
		if !state.block(w, state.Year) {
			next(w, r)
		}
	}
}
