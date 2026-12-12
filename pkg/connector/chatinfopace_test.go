package connector

import (
	"context"
	"testing"
	"time"
)

func TestChatInfoSlotSerializes(t *testing.T) {
	tc := &TelegramClient{}
	ctx := context.Background()

	release1, err := tc.acquireChatInfoSlot(ctx)
	if err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}

	acquired := make(chan struct{})
	go func() {
		release2, err := tc.acquireChatInfoSlot(ctx)
		if err != nil {
			t.Errorf("second acquire failed: %v", err)
			close(acquired)
			return
		}
		close(acquired)
		release2()
	}()

	select {
	case <-acquired:
		t.Fatal("second slot was acquired while the first was still held")
	case <-time.After(100 * time.Millisecond):
	}

	release1()
	select {
	case <-acquired:
	case <-time.After(2 * time.Second):
		t.Fatal("second slot was not acquired after release")
	}
}

func TestChatInfoSlotSpacesCalls(t *testing.T) {
	tc := &TelegramClient{}
	ctx := context.Background()

	release, err := tc.acquireChatInfoSlot(ctx)
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}
	release()

	start := time.Now()
	release, err = tc.acquireChatInfoSlot(ctx)
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}
	release()
	if elapsed := time.Since(start); elapsed < chatInfoMinInterval/2 {
		t.Fatalf("second call was not spaced: %s", elapsed)
	}
}

func TestChatInfoPauseBlocksNextCall(t *testing.T) {
	tc := &TelegramClient{}
	ctx := context.Background()
	tc.pauseChatInfo(300 * time.Millisecond)

	if left := tc.chatInfoFloodPause(); left <= 0 {
		t.Fatal("expected an active flood pause")
	}
	start := time.Now()
	release, err := tc.acquireChatInfoSlot(ctx)
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}
	release()
	if elapsed := time.Since(start); elapsed < 300*time.Millisecond {
		t.Fatalf("call was not held back by the flood pause: %s", elapsed)
	}
	if left := tc.chatInfoFloodPause(); left != 0 {
		t.Fatalf("pause should be over, still %s left", left)
	}
}

func TestChatInfoPauseKeepsLongest(t *testing.T) {
	tc := &TelegramClient{}
	tc.pauseChatInfo(50 * time.Millisecond)
	tc.pauseChatInfo(10 * time.Second)
	if left := tc.chatInfoFloodPause(); left < 9*time.Second {
		t.Fatalf("longer pause was overwritten, left %s", left)
	}
}

func TestChatInfoSlotHonoursContext(t *testing.T) {
	tc := &TelegramClient{}
	release, err := tc.acquireChatInfoSlot(context.Background())
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := tc.acquireChatInfoSlot(ctx); err == nil {
		t.Fatal("expected context error while the slot is held")
	}
}
