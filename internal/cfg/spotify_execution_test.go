package cfg

import "testing"

func TestSpotifyExecutionRequiresOptIn(t *testing.T) {
	for _, flag := range []string{"", "false", "true"} {
		config, err := loadConfig(func(key string) string {
			switch key {
			case SQLITE_ENABLED:
				return "true"
			case "KOITO_EXPERIMENTAL_SPOTIFY_IMPORT":
				return flag
			default:
				return ""
			}
		}, "test")
		if err != nil {
			t.Fatal(err)
		}
		if want := flag == "true"; config.spotifyImportExecution != want {
			t.Fatalf("execution enabled with flag %q: got %t, want %t", flag, config.spotifyImportExecution, want)
		}
	}
}
