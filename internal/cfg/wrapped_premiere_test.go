package cfg

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWrappedPremiereConfiguration(t *testing.T) {
	read := func(flag, zone, at string) (WrappedPremiereConfig, error) {
		env := map[string]string{
			"KOITO_WRAPPED_PREMIERE_LOCK": flag,
			"KOITO_WRAPPED_PREMIERE_TZ":   zone,
			"KOITO_WRAPPED_PREMIERE_AT":   at,
		}
		return loadWrappedPremiere(func(key string) string { return env[key] })
	}
	disabled, err := read("", "", "")
	require.NoError(t, err)
	require.Nil(t, disabled.Zone)
	enabled, err := read("true", "Europe/Berlin", "")
	require.NoError(t, err)
	require.Equal(t, "Europe/Berlin", enabled.Zone.String())
	require.Equal(t, "12-31T00:00", enabled.WallTime.Format("01-02T15:04"))
	custom, err := read("true", "UTC", "11-30T18:25")
	require.NoError(t, err)
	require.Equal(t, "11-30T18:25", custom.WallTime.Format("01-02T15:04"))
	for _, zone := range []string{"", "Local", "Invalid/Timezone"} {
		_, err = read("true", zone, "")
		require.Error(t, err)
	}
	for _, at := range []string{"02-29T00:00", "12-31T24:00", "12-31T00:00Z"} {
		_, err = read("true", "UTC", at)
		require.Error(t, err)
	}
}
