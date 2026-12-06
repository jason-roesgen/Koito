package db

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWrappedIdentityClassificationPriorityAndEvidence(t *testing.T) {
	identity := WrappedIdentity{FirstShare: .30, LeadingArtistShare: .35, RepeatSessionPlays: 15,
		EffectiveTracks: 18, EffectiveArtists: 6}
	identity.Dayparts[3].Plays = 35
	identity.Classify(100)
	require.Equal(t, "Explorer", identity.Dominant.Label)
	require.Equal(t, .30, identity.Dominant.Threshold)
	require.Len(t, identity.Characteristics, 4)
	require.Equal(t, "Loyalist", identity.Characteristics[0].Label)
	require.Equal(t, "Wide Rotation", identity.Characteristics[3].Label)
	identity.Classify(29)
	require.Nil(t, identity.Dominant)
	require.Empty(t, identity.Characteristics)
}
