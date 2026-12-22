package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/stretchr/testify/require"
)

type spotifyInvalidReportStore struct{ db.SpotifyHistoryPreviewStore }

func (spotifyInvalidReportStore) PreviewSpotifyHistory(_ context.Context, _ int32, _ string, _ spotifyhistory.Policy, _ spotifyhistory.Files, progress func(spotifyhistory.Progress) error) (spotifyhistory.Report, error) {
	outOfRange := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	return spotifyhistory.Report{Latest: &outOfRange}, progress(spotifyhistory.Progress{Eligible: 1})
}

func TestSpotifyReportEncodingFailureProducesTerminalError(t *testing.T) {
	var body bytes.Buffer
	file := multipart.NewWriter(&body)
	require.NoError(t, file.Close())
	request := httptest.NewRequest(http.MethodPost, "/preview?policy=completed", &body)
	request.Header.Set("Content-Type", file.FormDataContentType())
	request.Header.Set("X-Koito-Spotify-Preview", "1")
	request = request.WithContext(context.WithValue(request.Context(), middleware.UserContextKey, &models.User{ID: 1}))
	response := httptest.NewRecorder()
	spotifyHistoryPreviewHandler(spotifyInvalidReportStore{}, make(chan struct{}, 1))(response, request)
	require.Equal(t, "application/x-ndjson", response.Header().Get("Content-Type"))
	lines := bytes.Split(bytes.TrimSpace(response.Body.Bytes()), []byte("\n"))
	require.Len(t, lines, 2)
	require.JSONEq(t, `{"progress":{"analyzed":0,"eligible":1}}`, string(lines[0]))
	var errorMessage map[string]string
	require.NoError(t, json.Unmarshal(lines[1], &errorMessage))
	require.Equal(t, map[string]string{"error": "Spotify history preview failed"}, errorMessage)
}
