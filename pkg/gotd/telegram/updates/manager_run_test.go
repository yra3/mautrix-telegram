package updates

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"go.mau.fi/mautrix-telegram/pkg/gotd/tg"
)

type runTestHandler struct{}

func (runTestHandler) Handle(ctx context.Context, u tg.UpdatesClass) error { return nil }

// runTestAPI is an offline API stub: the manager only reaches
// updates.getDifference here and gets an "empty" difference back.
type runTestAPI struct{}

func (runTestAPI) UpdatesGetState(ctx context.Context) (*tg.UpdatesState, error) {
	return &tg.UpdatesState{Pts: 1, Date: 1}, nil
}

func (runTestAPI) UpdatesGetDifference(ctx context.Context, request *tg.UpdatesGetDifferenceRequest) (tg.UpdatesDifferenceClass, error) {
	return &tg.UpdatesDifferenceEmpty{Date: 1}, nil
}

func (runTestAPI) UpdatesGetChannelDifference(ctx context.Context, request *tg.UpdatesGetChannelDifferenceRequest) (tg.UpdatesChannelDifferenceClass, error) {
	return nil, nil
}

func (runTestAPI) ChannelsGetParticipant(ctx context.Context, request *tg.ChannelsGetParticipantRequest) (*tg.ChannelsChannelParticipant, error) {
	return nil, nil
}

// TestManagerRunCanBeRestarted guards the reconnect path: the telegram client
// restarts after a watchdog kick or a network blip, and a leftover internal
// state used to make the next Run fail with "already authorized" forever,
// leaving the login without update processing until the process restarted.
func TestManagerRunCanBeRestarted(t *testing.T) {
	const userID int64 = 42

	storage := newMemStorage()
	if err := storage.SetState(context.Background(), userID, State{Pts: 10, Qts: 0, Date: 10, Seq: 0}); err != nil {
		t.Fatalf("failed to seed storage: %v", err)
	}

	m := New(Config{
		Handler: runTestHandler{},
		Storage: storage,
		Logger:  zap.NewNop(),
	})

	runOnce := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		return m.Run(ctx, runTestAPI{}, userID, AuthOptions{})
	}

	for attempt := 1; attempt <= 3; attempt++ {
		err := runOnce()
		if err != nil && strings.Contains(err.Error(), "already authorized") {
			t.Fatalf("run #%d failed with a stale internal state: %v", attempt, err)
		}

		m.mux.Lock()
		released := m.state == nil
		m.mux.Unlock()
		if !released {
			t.Fatalf("run #%d returned but the internal state was not released", attempt)
		}
	}
}
