package spotifyhistory

const (
	ExecutionReady           = "ready"
	ExecutionRunning         = "running"
	ExecutionCancelRequested = "cancel_requested"
	ExecutionPaused          = "paused"
	ExecutionReviewRequired  = "review_required"
	ExecutionCompleted       = "completed"
	ExecutionFailed          = "failed"
	// Bound the replay evidence on one event in both the writer and portable format.
	MaxReplayLinks = 128
)

type Execution struct {
	State     string `json:"state"`
	Started   bool   `json:"started"`
	Retired   bool   `json:"retired"`
	Committed int64  `json:"committed"`
	Replayed  int64  `json:"replayed"`
	Excluded  int64  `json:"excluded"`
	Pending   int64  `json:"pending"`
	Conflicts int64  `json:"conflicts"`
	Failures  int64  `json:"failures"`
	Message   string `json:"message,omitempty"`
}

// ReplayLink is an explicitly reviewed exact-file occurrence that resolves to
// a previously committed event in the same Spotify account.
type ReplayLink struct {
	Occurrence string `json:"occurrence"`
	Origin     string `json:"origin"`
}
