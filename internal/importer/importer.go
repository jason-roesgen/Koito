package importer

import (
	"context"
	"fmt"
	"os"
	"path"
	"time"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/logger"
)

// runs after every importer
func finishImport(ctx context.Context, filename string, numImported int) error {
	l := logger.FromContext(ctx)
	completed := path.Join(cfg.ConfigDir(), "import_complete")
	if err := os.MkdirAll(completed, 0744); err != nil {
		return fmt.Errorf("create import_complete: %w", err)
	}
	if err := os.Rename(path.Join(cfg.ConfigDir(), "import", filename), path.Join(completed, filename)); err != nil {
		return fmt.Errorf("move import to import_complete: %w", err)
	}

	if numImported != 0 {
		l.Info().Msgf("Finished importing %s; imported %d items", filename, numImported)
	}
	return nil
}

// from https://stackoverflow.com/a/55093788 with modification to use cfg and check for zero values
func inImportTimeWindow(check time.Time) bool {
	end, start := cfg.ImportWindow()
	if start.IsZero() && end.IsZero() {
		return true
	}
	if !start.IsZero() && end.IsZero() {
		return !check.Before(start)
	}
	if start.IsZero() && !end.IsZero() {
		return !check.After(end)
	}
	return !check.Before(start) && !check.After(end)
}
