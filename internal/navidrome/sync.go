package navidrome

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/db"
)

var mbidFormat = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var isrcFormat = regexp.MustCompile(`^[A-Z]{2}[A-Z0-9]{3}[0-9]{7}$`)

type TrackMetadata struct {
	Title     string      `json:"title"`
	Artist    string      `json:"artist"`
	Album     string      `json:"album"`
	EditionID string      `json:"edition_id,omitempty"`
	Version   string      `json:"version,omitempty"`
	MBID      string      `json:"recording_mbid,omitempty"`
	ISRC      []string    `json:"isrc,omitempty"`
	Artists   []artistRef `json:"artists,omitempty"`
	Genres    []string    `json:"genres,omitempty"`
	Moods     []string    `json:"moods,omitempty"`
	BPM       int         `json:"bpm,omitempty"`
	Duration  int64       `json:"duration_seconds,omitempty"`
}

type albumTrack struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Disc     int    `json:"disc,omitempty"`
	Position int    `json:"position,omitempty"`
}

type AlbumMetadata struct {
	Name                string       `json:"name"`
	Version             string       `json:"version,omitempty"`
	MBID                string       `json:"release_mbid,omitempty"`
	Artists             []artistRef  `json:"artists,omitempty"`
	Genres              []string     `json:"genres,omitempty"`
	Moods               []string     `json:"moods,omitempty"`
	ReleaseTypes        []string     `json:"release_types,omitempty"`
	ReleaseDate         string       `json:"release_date,omitempty"`
	OriginalReleaseDate string       `json:"original_release_date,omitempty"`
	DeclaredTracks      int          `json:"declared_tracks,omitempty"`
	TracklistVerified   bool         `json:"tracklist_verified"`
	Tracks              []albumTrack `json:"tracks,omitempty"`
}

type Coverage struct {
	Tracks  int   `json:"tracks"`
	Plays   int64 `json:"plays"`
	Seconds int64 `json:"estimated_seconds"`
	Generic int   `json:"generic_tracks"`
}

type Issue struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type Report struct {
	ObservedAt   time.Time            `json:"observed_at"`
	Discovered   int                  `json:"discovered"`
	Matched      int                  `json:"matched"`
	Unmatched    int                  `json:"unmatched"`
	Ambiguous    int                  `json:"ambiguous"`
	KoitoTracks  int                  `json:"koito_tracks"`
	TotalPlays   int64                `json:"total_plays"`
	TotalSeconds int64                `json:"total_estimated_seconds"`
	Fields       map[string]*Coverage `json:"fields"`
	Issues       []Issue              `json:"issues"`
}

var fieldKeys = []string{"genre", "mood", "bpm", "release_date", "original_release_date", "release_type",
	"album_track_count", "album_tracklist", "recording_mbid", "release_mbid", "artist_mbid", "isrc", "navidrome_id"}

type signature struct{ title, artist, album string }

func key(title, artist, album string) signature {
	return signature{normalize(title), normalize(artist), normalize(album)}
}

func songKey(song wireSong) signature {
	if song.Version != "" {
		// Older Koito rows have no version field. Require the qualifier in the stored title.
		return key(song.Title+" ("+song.Version+")", cmp.Or(song.DisplayArtist, song.Artist), song.Album)
	}
	return key(song.Title, cmp.Or(song.DisplayArtist, song.Artist), song.Album)
}

func musicBrainz(value string) string {
	value = normalize(value)
	if mbidFormat.MatchString(value) {
		return value
	}
	return ""
}

func trackMetadata(song wireSong) TrackMetadata {
	t := TrackMetadata{Title: song.Title, Artist: cmp.Or(song.DisplayArtist, song.Artist), Album: song.Album, EditionID: song.AlbumID,
		Version: song.Version, MBID: musicBrainz(song.MBID), Artists: song.Artists, Genres: genres(song.Genres, song.Genre),
		Moods: tags(song.Moods), Duration: max(0, song.Duration)}
	if song.BPM > 0 && song.BPM <= 999 {
		t.BPM = song.BPM
	}
	for _, value := range song.ISRC {
		code := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(value), "-", ""))
		if isrcFormat.MatchString(code) && !slices.Contains(t.ISRC, code) {
			t.ISRC = append(t.ISRC, code)
		}
	}
	return t
}

func (i Inventory) Plan(source string, catalog db.MetadataCatalog, now time.Time) (db.MetadataSnapshot, Report) {
	snapshot := db.MetadataSnapshot{Source: source, ObservedAt: now.Unix(), Catalog: catalog.Tracks}
	report := Report{ObservedAt: now.UTC(), Discovered: len(i.Songs), KoitoTracks: len(catalog.Tracks),
		Fields: map[string]*Coverage{}, Issues: []Issue{}}
	for _, name := range fieldKeys {
		report.Fields[name] = &Coverage{}
	}
	for _, weight := range catalog.Weights {
		report.TotalPlays += weight.Plays
		report.TotalSeconds += weight.Seconds
	}
	locals := map[int64]db.MetadataIdentity{}
	recordings := map[string][]db.MetadataIdentity{}
	fallback := map[signature][]db.MetadataIdentity{}
	for _, local := range catalog.Tracks {
		locals[local.ID] = local
		if id := musicBrainz(local.RecordingMBID); id != "" {
			recordings[id] = append(recordings[id], local)
		}
		matchKey := key(local.Title, local.Artist, local.Album)
		if matchKey.title != "" && matchKey.artist != "" && matchKey.album != "" && local.Duration > 0 {
			fallback[matchKey] = append(fallback[matchKey], local)
		}
	}
	tracklists := map[string][]albumTrack{}
	for _, song := range i.Songs {
		tracklists[song.AlbumID] = append(tracklists[song.AlbumID], albumTrack{song.ID, song.Title, song.DiscNumber, song.Track})
	}
	matches := make([]candidate, len(i.Songs))
	claims := map[int64]int{}
	for index, song := range i.Songs {
		m := match(song, i.Albums[song.AlbumID], catalog.Previous[song.ID], locals, recordings, fallback)
		matches[index] = m
		if m.id != 0 {
			claims[m.id]++
		}
	}
	editions := map[string]AlbumMetadata{}
	issueCounts := map[string]int{}
	for index, song := range i.Songs {
		m := matches[index]
		if m.id == 0 || claims[m.id] > 1 {
			if m.id != 0 {
				m.reason = "Multiple library recordings claim the same Koito track"
				m.ambiguous = true
			}
			status := "unmatched"
			if m.ambiguous {
				status = "ambiguous"
				report.Ambiguous++
			} else {
				report.Unmatched++
			}
			if issueCounts[status] < 20 {
				report.Issues = append(report.Issues, Issue{song.Title, cmp.Or(song.DisplayArtist, song.Artist), status, m.reason})
				issueCounts[status]++
			}
			continue
		}
		report.Matched++
		t := trackMetadata(song)
		var album AlbumMetadata
		albumID := ""
		if remote, ok := i.Albums[song.AlbumID]; ok {
			local := locals[m.id]
			localMBID, remoteMBID := musicBrainz(local.ReleaseMBID), musicBrainz(remote.MBID)
			if localMBID != "" && localMBID == remoteMBID ||
				!conflict(localMBID, remoteMBID) && remote.Version == "" &&
					normalize(local.Album) != "" && normalize(local.Album) == normalize(remote.Name) {
				albumID = song.AlbumID
				album, ok = editions[albumID]
				if !ok {
					album = edition(remote, tracklists[albumID])
					editions[albumID] = album
					snapshot.Albums = append(snapshot.Albums, db.MetadataEdition{ExternalID: albumID, JSON: asJSON(album)})
				}
			}
		}
		snapshot.Tracks = append(snapshot.Tracks, db.MetadataLink{
			TrackID: m.id, ExternalID: song.ID, AlbumID: albumID, Method: m.method, JSON: asJSON(t),
		})
		report.addCoverage(t, album, catalog.Weights[m.id])
	}
	snapshot.Report = asJSON(report)
	return snapshot, report
}

func asJSON(data any) string {
	// All payloads use only strings, integers, bools, arrays, maps and a current UTC timestamp.
	body, err := json.Marshal(data)
	if err != nil {
		panic(err)
	}
	return string(body)
}

func edition(remote wireAlbum, list []albumTrack) AlbumMetadata {
	slices.SortFunc(list, func(a, b albumTrack) int {
		return cmp.Or(cmp.Compare(a.Disc, b.Disc), cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
	})
	count := max(0, remote.SongCount)
	return AlbumMetadata{Name: remote.Name, Version: remote.Version, MBID: musicBrainz(remote.MBID), Artists: remote.Artists,
		Genres: genres(remote.Genres, remote.Genre), Moods: tags(remote.Moods), ReleaseTypes: tags(remote.ReleaseTypes),
		ReleaseDate: dateLabel(remote.ReleaseDate), OriginalReleaseDate: dateLabel(remote.OriginalReleaseDate),
		DeclaredTracks: count, Tracks: list, TracklistVerified: count > 0 && count == len(list)}
}

type candidate struct {
	id             int64
	method, reason string
	ambiguous      bool
}

func conflict(a, b string) bool { return a != "" && b != "" && a != b }

func match(song wireSong, album wireAlbum, previous db.MetadataLink, locals map[int64]db.MetadataIdentity,
	recordings map[string][]db.MetadataIdentity, fallback map[signature][]db.MetadataIdentity) candidate {
	id := musicBrainz(song.MBID)
	if song.MBID != "" && id == "" {
		return candidate{reason: "Malformed recording MusicBrainz ID", ambiguous: true}
	}
	albumID := musicBrainz(album.MBID)
	eligible := func(t db.MetadataIdentity) bool {
		return !conflict(id, musicBrainz(t.RecordingMBID)) && !conflict(albumID, musicBrainz(t.ReleaseMBID)) &&
			(song.Version == "" || songKey(song).title == normalize(t.Title))
	}
	if indexed := recordings[id]; len(indexed) > 0 {
		if len(indexed) != 1 || !eligible(indexed[0]) || previous.TrackID != 0 && previous.TrackID != indexed[0].ID {
			return candidate{reason: "Conflicting MusicBrainz ID, edition or previous link", ambiguous: true}
		}
		return candidate{id: indexed[0].ID, method: "musicbrainz"}
	}
	candidates := fallback[songKey(song)]
	if len(candidates) > 1 {
		return candidate{reason: "Multiple Koito tracks share the title, artist and album", ambiguous: true}
	}
	if len(candidates) == 1 {
		t := candidates[0]
		if !eligible(t) || previous.TrackID != 0 && previous.TrackID != t.ID ||
			album.Version != "" && (albumID == "" || albumID != musicBrainz(t.ReleaseMBID)) {
			return candidate{reason: "Conflicting identifier or previous link", ambiguous: true}
		}
		if song.Duration > 0 && song.Duration >= t.Duration-2 && song.Duration <= t.Duration+2 {
			if previous.TrackID == t.ID {
				var prior TrackMetadata
				_ = json.Unmarshal([]byte(previous.JSON), &prior)
				if conflict(prior.MBID, id) || disjointISRC(prior.ISRC, trackMetadata(song).ISRC) {
					return candidate{reason: "Recording identifiers changed on a previous link", ambiguous: true}
				}
			}
			return candidate{id: t.ID, method: "metadata"}
		}
	}
	// External IDs can survive retagging. Reuse one only with independently
	// corroborating recording and edition IDs, and make sure Koito still has that track.
	if previous.TrackID != 0 {
		var prior TrackMetadata
		_ = json.Unmarshal([]byte(previous.JSON), &prior)
		t, ok := locals[previous.TrackID]
		if ok && eligible(t) && id != "" && prior.MBID == id && song.AlbumID != "" && song.AlbumID == prior.EditionID {
			return candidate{id: t.ID, method: "confirmed_link"}
		}
		return candidate{reason: "Previous link could not be revalidated", ambiguous: true}
	}
	return candidate{reason: "No compatible MusicBrainz ID or unique title, artist, album and duration"}
}

func disjointISRC(previous, current []string) bool {
	if len(previous) == 0 || len(current) == 0 {
		return false
	}
	for _, value := range current {
		if slices.Contains(previous, value) {
			return false
		}
	}
	return true
}

// TagCategory supplies the same case, whitespace and placeholder rules for
// the synchronization coverage report and listening analytics.
func TagCategory(label string) (key string, generic bool) {
	key = normalize(label)
	switch key {
	case "unknown", "other", "misc", "miscellaneous", "uncategorized", "various", "various genres", "none", "n/a", "untagged", "undefined", "not set":
		return "", true
	default:
		return key, false
	}
}

func tagCoverage(values []string) (usable, generic bool) {
	for _, label := range values {
		key, placeholder := TagCategory(label)
		usable = usable || key != ""
		generic = generic || placeholder
	}
	return
}

func (r Report) addCoverage(track TrackMetadata, album AlbumMetadata, weight db.MetadataWeight) {
	genre, genericGenre := tagCoverage(track.Genres)
	mood, genericMood := tagCoverage(track.Moods)
	if genericGenre {
		r.Fields["genre"].Generic++
	}
	if genericMood {
		r.Fields["mood"].Generic++
	}
	present := []bool{genre, mood, track.BPM > 0, album.ReleaseDate != "", album.OriginalReleaseDate != "", len(album.ReleaseTypes) > 0,
		album.DeclaredTracks > 0, album.TracklistVerified, track.MBID != "", album.MBID != "",
		slices.ContainsFunc(track.Artists, func(artist artistRef) bool { return musicBrainz(artist.MBID) != "" }), len(track.ISRC) > 0, true}
	for index, ok := range present {
		if ok {
			c := r.Fields[fieldKeys[index]]
			c.Tracks++
			c.Plays += weight.Plays
			c.Seconds += weight.Seconds
		}
	}
}
