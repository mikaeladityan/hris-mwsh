package clean

import "time"

const (
	// challengeLife is the life of a challenge, so a stolen one dies fast.
	challengeLife = 120 * time.Second
	// photoMaxBytes caps a photo upload.
	photoMaxBytes = 2 << 20
)
