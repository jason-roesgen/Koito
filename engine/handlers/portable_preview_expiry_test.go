package handlers

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPortablePreviewExpiredForeignAndSingleUse(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	p := portablePreviews{1: {id: "old", expires: now}, 2: {id: "new", expires: now.Add(time.Minute)}}
	_, ok := p.consume(1, "old", now)
	require.False(t, ok)
	_, ok = p.consume(1, "new", now)
	require.False(t, ok)
	p.prune(now)
	require.Len(t, p, 1)
	item, ok := p.consume(2, "new", now)
	require.True(t, ok)
	require.Equal(t, "new", item.id)
	_, ok = p.consume(2, "new", now)
	require.False(t, ok)
}
