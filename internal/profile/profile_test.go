package profile

import (
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/navidrome"
	"github.com/stretchr/testify/require"
)

func TestProfileAttributionAndCoverage(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	tags := map[int32]Tags{
		1: CatalogTags(navidrome.TrackMetadata{Genres: []string{" Soul ", "SOUL", "Jazz"}, Moods: []string{"Calm"}, BPM: 120},
			navidrome.AlbumMetadata{OriginalReleaseDate: "1989", ReleaseDate: "2024-01-01"}),
		2: CatalogTags(navidrome.TrackMetadata{Genres: []string{"jazz"}, BPM: 80}, navidrome.AlbumMetadata{ReleaseDate: "2020-03"}),
		3: CatalogTags(navidrome.TrackMetadata{Genres: []string{"Unknown"}}, navidrome.AlbumMetadata{}),
		4: CatalogTags(navidrome.TrackMetadata{}, navidrome.AlbumMetadata{}),
	}
	opts := db.ProfileOptions{Period: db.ProfilePeriod{Start: time.Date(2024, 1, 1, 0, 0, 0, 0, loc), End: time.Date(2025, 1, 1, 0, 0, 0, 0, loc), Timezone: loc},
		Metric: "plays", Credit: "full", Dimension: "genres", Category: "jazz"}
	b := New(opts, tags, true)
	b.Add(1, time.Date(2024, 2, 29, 5, 0, 0, 0, loc), 300)
	b.Add(2, time.Date(2024, 3, 1, 22, 0, 0, 0, loc), 100)
	b.Add(3, time.Date(2024, 3, 1, 22, 0, 0, 0, loc), 0)
	b.Add(4, time.Date(2024, 3, 1, 22, 0, 0, 0, loc), 100)
	b.Add(5, time.Date(2024, 3, 1, 22, 0, 0, 0, loc), 200)
	report, selected := b.Finish()
	got := report.Dimensions["genres"]
	require.Equal(t, db.ProfileWeight{Plays: 5, Seconds: 700}, report.Totals)
	require.Equal(t, db.ProfileCoverage{
		Covered: db.ProfileWeight{Plays: 2, Seconds: 400}, Generic: db.ProfileWeight{Plays: 1},
		Missing: db.ProfileWeight{Plays: 1, Seconds: 100}, Unknown: db.ProfileWeight{Plays: 1, Seconds: 200},
	}, got.Coverage)
	require.Equal(t, "jazz", got.Categories[0].Key)
	require.Equal(t, db.ProfileWeight{Plays: 1.5, Seconds: 250}, got.Categories[0].Fraction)
	require.Equal(t, db.ProfileWeight{Plays: 2, Seconds: 400}, got.Categories[0].Full)
	require.Equal(t, 1.6, got.EffectiveCategories.Plays)
	require.Equal(t, "2024-02", got.Months[1].Month)
	require.EqualValues(t, .5, got.Months[1].Categories["soul"].Plays)
	require.EqualValues(t, 1, got.Dayparts[0].Covered.Plays)
	require.Equal(t, "jazz", got.Dayparts[3].Leaders[0].Key)
	require.Equal(t, 1, len(report.Dimensions["moods"].Categories))
	require.Equal(t, "1980s", report.Dimensions["decades"].Categories[0].Key)
	require.EqualValues(t, 27.25, *report.ReleaseAge.Time)
	require.EqualValues(t, 110, *report.Tempo.Time)
	require.Len(t, selected, 2)
}

func TestBlankMetadataStaysUnknown(t *testing.T) {
	b := New(db.ProfileOptions{Period: db.ProfilePeriod{End: time.Now(), Timezone: time.UTC}}, nil, false)
	b.Add(1, time.Now(), 0)
	p, _ := b.Finish()
	require.False(t, p.SourceAvailable)
	require.Nil(t, p.Tempo.Plays)
	require.Empty(t, p.Dimensions["decades"].Categories)
	require.EqualValues(t, 1, p.Dimensions["genres"].Coverage.Unknown.Plays)
}

func TestFullCreditReordersWithoutChangingShares(t *testing.T) {
	local := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	opts := db.ProfileOptions{Period: db.ProfilePeriod{Start: local, End: local.AddDate(1, 0, 0), Timezone: time.UTC}, Metric: "plays", Credit: "fractional"}
	tags := map[int32]Tags{
		1: CatalogTags(navidrome.TrackMetadata{Genres: []string{"Ambient", "Jazz"}}, navidrome.AlbumMetadata{}),
		2: CatalogTags(navidrome.TrackMetadata{Genres: []string{"Soul"}}, navidrome.AlbumMetadata{}),
	}
	got := func(credit string) *db.ProfileDimension {
		opts.Credit = credit
		builder := New(opts, tags, true)
		for _, id := range []int32{1, 1, 1, 2, 2} {
			builder.Add(id, local, 160)
		}
		result, _ := builder.Finish()
		return result.Dimensions["genres"]
	}
	fractional, full := got("fractional"), got("full")
	require.Equal(t, "Soul", fractional.Categories[0].Label)
	require.Equal(t, "Ambient", full.Categories[0].Label)
	require.Equal(t, fractional.Categories[1], full.Categories[0])
	require.Equal(t, fractional.EffectiveCategories, full.EffectiveCategories)
}
