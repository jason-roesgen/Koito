package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestListenPersistenceErrorReportsTemporaryWriterContention(t *testing.T) {
	path := filepath.Join(t.TempDir(), "busy.sqlite")
	holder, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	t.Cleanup(func() { holder.Close() })
	_, err = holder.Exec("CREATE TABLE fixture(id INTEGER PRIMARY KEY)")
	require.NoError(t, err)
	tx, err := holder.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec("INSERT INTO fixture VALUES(1)")
	require.NoError(t, err)

	other, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	t.Cleanup(func() { other.Close() })
	_, err = other.Exec("INSERT INTO fixture VALUES(2)")
	require.Error(t, err)
	busy := httptest.NewRecorder()
	writeListenPersistenceError(busy, fmt.Errorf("wrapped catalog error: %w", err))
	require.Equal(t, http.StatusServiceUnavailable, busy.Code)
	require.Equal(t, "5", busy.Header().Get("Retry-After"))
	require.Contains(t, busy.Body.String(), "retry the original submission")

	permanent := httptest.NewRecorder()
	writeListenPersistenceError(permanent, errors.New("unrecoverable synthetic write error"))
	require.Equal(t, http.StatusInternalServerError, permanent.Code)
	require.Empty(t, permanent.Header().Get("Retry-After"))

	require.NoError(t, tx.Commit())
	var rows int
	require.NoError(t, other.QueryRow("SELECT COUNT(*) FROM fixture").Scan(&rows))
	require.Equal(t, 1, rows)
}
