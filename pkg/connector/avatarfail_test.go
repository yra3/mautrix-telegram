package connector

import (
	"testing"
	"time"

	"go.mau.fi/mautrix-telegram/pkg/connector/ids"
)

func TestAvatarFailureCache(t *testing.T) {
	tc := &TelegramClient{}
	key := avatarFailureKey(ids.PeerTypeChannel, 42, 7)

	if _, failed := tc.avatarRecentlyFailed(key); failed {
		t.Fatal("fresh cache reported a failure")
	}

	tc.markAvatarFailure(key)
	left, failed := tc.avatarRecentlyFailed(key)
	if !failed {
		t.Fatal("expected cached failure")
	}
	if left <= 0 || left > avatarFailureTTL {
		t.Fatalf("unexpected backoff %s", left)
	}

	tc.clearAvatarFailure(key)
	if _, failed := tc.avatarRecentlyFailed(key); failed {
		t.Fatal("cleared failure is still reported")
	}

	// An expired entry must not block the next attempt.
	tc.markAvatarFailure(key)
	tc.avatarFailLock.Lock()
	tc.avatarFailures[key] = time.Now().Add(-time.Second)
	tc.avatarFailLock.Unlock()
	if _, failed := tc.avatarRecentlyFailed(key); failed {
		t.Fatal("expired failure is still reported")
	}
}

func TestAvatarFailureKeyIsPerPhoto(t *testing.T) {
	if avatarFailureKey(ids.PeerTypeChannel, 42, 7) == avatarFailureKey(ids.PeerTypeChannel, 42, 8) {
		t.Fatal("different photos must not share a backoff entry")
	}
	if avatarFailureKey(ids.PeerTypeChannel, 42, 7) == avatarFailureKey(ids.PeerTypeUser, 42, 7) {
		t.Fatal("different peer types must not share a backoff entry")
	}
}

func TestAvatarFailureCachePrunesExpired(t *testing.T) {
	tc := &TelegramClient{}
	for i := int64(0); i < avatarFailureMaxItems; i++ {
		tc.markAvatarFailure(avatarFailureKey(ids.PeerTypeChannel, i, 1))
	}
	// Expire everything, then make room by adding one more marked entry.
	tc.avatarFailLock.Lock()
	for k := range tc.avatarFailures {
		tc.avatarFailures[k] = time.Now().Add(-time.Second)
	}
	tc.avatarFailLock.Unlock()
	tc.markAvatarFailure(avatarFailureKey(ids.PeerTypeChannel, 1, 1))

	tc.avatarFailLock.Lock()
	size := len(tc.avatarFailures)
	tc.avatarFailLock.Unlock()
	if size > avatarFailureMaxItems {
		t.Fatalf("cache grew past the cap: %d", size)
	}
}
