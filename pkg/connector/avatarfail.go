package connector

import (
	"fmt"
	"time"

	"go.mau.fi/mautrix-telegram/pkg/connector/ids"
)

const (
	// avatarFailureTTL is how long a failed avatar download is remembered.
	// Telegram answers file requests with FLOOD_WAIT fairly aggressively, and
	// the downloader retries a single file up to ten times, sleeping the full
	// flood wait between attempts. Without this cache every profile update
	// retries the same failing download, which keeps the (serial) update
	// handler parked inside flood waits for minutes.
	avatarFailureTTL = 30 * time.Minute

	// avatarFailureMaxItems bounds the cache so a busy account cannot grow it
	// without limit.
	avatarFailureMaxItems = 2048
)

func avatarFailureKey(peerType ids.PeerType, peerID, photoID int64) string {
	return fmt.Sprintf("%s:%d:%d", peerType, peerID, photoID)
}

// avatarRecentlyFailed reports whether a download of this exact avatar already
// failed recently, and how long the backoff still lasts.
func (tc *TelegramClient) avatarRecentlyFailed(key string) (time.Duration, bool) {
	tc.avatarFailLock.Lock()
	defer tc.avatarFailLock.Unlock()
	until, ok := tc.avatarFailures[key]
	if !ok {
		return 0, false
	}
	left := time.Until(until)
	if left <= 0 {
		delete(tc.avatarFailures, key)
		return 0, false
	}
	return left, true
}

func (tc *TelegramClient) markAvatarFailure(key string) {
	tc.avatarFailLock.Lock()
	defer tc.avatarFailLock.Unlock()
	if tc.avatarFailures == nil {
		tc.avatarFailures = make(map[string]time.Time, 16)
	}
	if len(tc.avatarFailures) >= avatarFailureMaxItems {
		now := time.Now()
		for k, until := range tc.avatarFailures {
			if now.After(until) {
				delete(tc.avatarFailures, k)
			}
		}
		if len(tc.avatarFailures) >= avatarFailureMaxItems {
			tc.avatarFailures = make(map[string]time.Time, 16)
		}
	}
	tc.avatarFailures[key] = time.Now().Add(avatarFailureTTL)
}

func (tc *TelegramClient) clearAvatarFailure(key string) {
	tc.avatarFailLock.Lock()
	defer tc.avatarFailLock.Unlock()
	delete(tc.avatarFailures, key)
}
