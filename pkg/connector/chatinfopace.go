package connector

import (
	"context"
	"time"

	"go.mau.fi/mautrix-telegram/pkg/gotd/tgerr"
)

const (
	// chatInfoMinInterval is the minimum spacing between two GetChatInfo RPC
	// rounds for one Telegram account. Portal creation for a backlog of chats
	// would otherwise fire a burst of ChannelsGetFullChannel / MessagesGetFullChat
	// calls, which Telegram answers with FLOOD_WAIT.
	chatInfoMinInterval = 500 * time.Millisecond

	// chatInfoFloodPad is added to a flood wait before chat-info calls resume, so
	// the next call does not land exactly on the deadline.
	chatInfoFloodPad = time.Second
)

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// chatInfoSemaphore lazily creates the one-slot semaphore that serializes
// chat-info calls for this login.
func (tc *TelegramClient) chatInfoSemaphore() chan struct{} {
	tc.chatInfoOnce.Do(func() {
		tc.chatInfoSem = make(chan struct{}, 1)
	})
	return tc.chatInfoSem
}

// acquireChatInfoSlot serializes GetChatInfo calls for this login, spaces them
// by chatInfoMinInterval and honours a shared flood pause. The returned function
// must be called to release the slot. Waiting respects ctx cancellation.
func (tc *TelegramClient) acquireChatInfoSlot(ctx context.Context) (func(), error) {
	sem := tc.chatInfoSemaphore()
	select {
	case sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	for {
		tc.chatInfoStateMu.Lock()
		target := tc.chatInfoNext
		if tc.chatInfoBlocked.After(target) {
			target = tc.chatInfoBlocked
		}
		tc.chatInfoStateMu.Unlock()

		if wait := time.Until(target); wait > 0 {
			if err := sleepCtx(ctx, wait); err != nil {
				<-sem
				return nil, err
			}
			continue
		}
		tc.chatInfoStateMu.Lock()
		tc.chatInfoNext = time.Now().Add(chatInfoMinInterval)
		tc.chatInfoStateMu.Unlock()
		return func() { <-sem }, nil
	}
}

// pauseChatInfo blocks every chat-info call of this login until the given flood
// wait elapses, so replies to one FLOOD_WAIT do not immediately trigger another.
func (tc *TelegramClient) pauseChatInfo(flood time.Duration) {
	until := time.Now().Add(flood + chatInfoFloodPad)
	tc.chatInfoStateMu.Lock()
	if until.After(tc.chatInfoBlocked) {
		tc.chatInfoBlocked = until
	}
	tc.chatInfoStateMu.Unlock()
}

// chatInfoFloodPause reports the currently active pause, if any.
func (tc *TelegramClient) chatInfoFloodPause() time.Duration {
	tc.chatInfoStateMu.Lock()
	defer tc.chatInfoStateMu.Unlock()
	if left := time.Until(tc.chatInfoBlocked); left > 0 {
		return left
	}
	return 0
}

// floodWaitOf returns the FLOOD_WAIT duration carried by err, if any.
func floodWaitOf(err error) (time.Duration, bool) {
	if err == nil {
		return 0, false
	}
	return tgerr.AsFloodWait(err)
}
