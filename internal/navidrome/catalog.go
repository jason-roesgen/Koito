package navidrome

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const pageSize = 250
const maxItems = 50_000
const MaxInventoryBytes = 64 << 20

type namedGenre struct{ Name string }
type artistRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	MBID string `json:"musicBrainzId,omitempty"`
}
type releaseDate struct{ Year, Month, Day int }

type wireSong struct {
	ID, Title, Album, AlbumID, Artist, DisplayArtist, Genre, Version string
	MBID                                                             string `json:"musicBrainzId"`
	ISRC, Moods                                                      []string
	Genres                                                           []namedGenre
	Artists                                                          []artistRef
	Duration                                                         int64
	DiscNumber, Track, BPM                                           int
}

type wireAlbum struct {
	ID, Name, Version, Genre         string
	MBID                             string `json:"musicBrainzId"`
	SongCount                        int
	ReleaseDate, OriginalReleaseDate releaseDate
	Moods, ReleaseTypes              []string
	Genres                           []namedGenre
	Artists                          []artistRef
}

type Inventory struct {
	Songs  []wireSong
	Albums map[string]wireAlbum
}

type PageReader func(context.Context, url.Values) ([]byte, error)

func Fetch(ctx context.Context, read PageReader, folder string) (Inventory, error) {
	inventory := Inventory{Albums: map[string]wireAlbum{}}
	songIDs := map[string]bool{}
	var totalBytes int
	for _, kind := range []string{"song", "album"} {
		for offset := 0; ; {
			query := url.Values{"query": {""}, "songCount": {"0"}, "artistCount": {"0"}, "albumCount": {"0"}}
			query.Set(kind+"Count", strconv.Itoa(pageSize))
			query.Set(kind+"Offset", strconv.Itoa(offset))
			if folder != "" {
				query.Set("musicFolderId", folder)
			}
			body, err := read(ctx, query)
			if err != nil {
				return Inventory{}, err
			}
			totalBytes += len(body)
			if totalBytes > MaxInventoryBytes {
				return Inventory{}, errors.New("Navidrome inventory exceeds the response budget")
			}
			var envelope struct {
				Response struct {
					Status string
					Search *struct {
						Songs  []wireSong  `json:"song"`
						Albums []wireAlbum `json:"album"`
					} `json:"searchResult3"`
				} `json:"subsonic-response"`
			}
			if json.Unmarshal(body, &envelope) != nil || envelope.Response.Status != "ok" || envelope.Response.Search == nil {
				return Inventory{}, errors.New("invalid Navidrome search response")
			}
			page := envelope.Response.Search
			n := len(page.Albums)
			if kind == "song" {
				n = len(page.Songs)
			}
			if n > pageSize || offset+n > maxItems {
				return Inventory{}, errors.New("Navidrome inventory exceeds the item limit")
			}
			for _, song := range page.Songs {
				if kind != "song" || song.ID == "" || songIDs[song.ID] {
					return Inventory{}, errors.New("invalid or duplicate song in Navidrome inventory")
				}
				songIDs[song.ID] = true
				inventory.Songs = append(inventory.Songs, song)
			}
			for _, album := range page.Albums {
				if _, exists := inventory.Albums[album.ID]; kind != "album" || album.ID == "" || exists {
					return Inventory{}, errors.New("invalid or duplicate album in Navidrome inventory")
				}
				inventory.Albums[album.ID] = album
			}
			if n == 0 {
				break
			}
			offset += n
		}
	}
	return inventory, nil
}

func dateLabel(d releaseDate) string {
	if d.Year < 1 || d.Year > 9999 || d.Month < 0 || d.Month > 12 || d.Day < 0 || d.Day > 31 {
		return ""
	}
	if d.Month == 0 && d.Day == 0 {
		return fmt.Sprintf("%04d", d.Year)
	}
	if d.Month == 0 {
		return ""
	}
	if d.Day == 0 {
		return fmt.Sprintf("%04d-%02d", d.Year, d.Month)
	}
	at := time.Date(d.Year, time.Month(d.Month), d.Day, 0, 0, 0, 0, time.UTC)
	if at.Month() != time.Month(d.Month) {
		return ""
	}
	return at.Format(time.DateOnly)
}

func normalize(v string) string {
	return strings.ToLower(strings.Join(strings.Fields(v), " "))
}

func tags(values []string) []string {
	var result []string
	seen := map[string]bool{}
	for _, value := range values {
		key := normalize(value)
		if key != "" && !seen[key] {
			result = append(result, strings.TrimSpace(value))
			seen[key] = true
		}
	}
	return result
}

func genres(extended []namedGenre, legacy string) []string {
	values := make([]string, 0, len(extended))
	for _, item := range extended {
		values = append(values, item.Name)
	}
	if len(tags(values)) == 0 {
		values = []string{legacy}
	}
	return tags(values)
}
