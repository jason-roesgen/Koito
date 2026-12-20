package cfg

import (
	"fmt"
	"strconv"
	"time"
)

type WrappedPremiereConfig struct {
	Zone     *time.Location
	WallTime time.Time
}

func WrappedPremiere() WrappedPremiereConfig { return globalConfig.wrappedPremiere }

func loadWrappedPremiere(getenv func(string) string) (WrappedPremiereConfig, error) {
	var settings WrappedPremiereConfig
	flag := getenv("KOITO_WRAPPED_PREMIERE_LOCK")
	if flag == "" {
		return settings, nil
	}
	enabled, err := strconv.ParseBool(flag)
	if err != nil {
		return settings, fmt.Errorf("invalid KOITO_WRAPPED_PREMIERE_LOCK: use true or false")
	}
	if !enabled {
		return settings, nil
	}
	timezone := getenv("KOITO_WRAPPED_PREMIERE_TZ")
	if timezone == "" || timezone == "Local" {
		return settings, fmt.Errorf("KOITO_WRAPPED_PREMIERE_TZ must name an explicit timezone")
	}
	zone, err := time.LoadLocation(timezone)
	if err != nil {
		return settings, fmt.Errorf("invalid KOITO_WRAPPED_PREMIERE_TZ: %w", err)
	}
	at := getenv("KOITO_WRAPPED_PREMIERE_AT")
	if at == "" {
		at = "12-31T00:00"
	}
	// A non-leap reference year prevents a date that is invalid in some years.
	wall, err := time.Parse("2006-01-02T15:04", "2001-"+at)
	if err != nil {
		return settings, fmt.Errorf("invalid KOITO_WRAPPED_PREMIERE_AT: use MM-DDTHH:mm")
	}
	return WrappedPremiereConfig{Zone: zone, WallTime: wall}, nil
}
