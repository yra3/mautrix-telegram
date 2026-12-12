package telegram

import (
	"context"
	"sync"
	"time"

	"go.mau.fi/mautrix-telegram/pkg/gotd/bin"
	"go.mau.fi/mautrix-telegram/pkg/gotd/tg"
	"go.mau.fi/mautrix-telegram/pkg/gotd/tgerr"
)

// fileFloodGate pauses file transfers of one account while a FLOOD_WAIT from
// Telegram is in effect. Without it every concurrent download keeps hitting
// the API on its own schedule, which extends the flood wait instead of letting
// it expire.
type fileFloodGate struct {
	mu    sync.Mutex
	until time.Time
}

func (g *fileFloodGate) block(d time.Duration) {
	until := time.Now().Add(d + time.Second)
	g.mu.Lock()
	if until.After(g.until) {
		g.until = until
	}
	g.mu.Unlock()
}

func (g *fileFloodGate) wait(ctx context.Context) error {
	for {
		g.mu.Lock()
		wait := time.Until(g.until)
		g.mu.Unlock()
		if wait <= 0 {
			return nil
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		}
	}
}

// blockedFor reports how long the gate still stays closed.
func (g *fileFloodGate) blockedFor() time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	if left := time.Until(g.until); left > 0 {
		return left
	}
	return 0
}

func isFileRequest(input bin.Encoder) bool {
	switch input.(type) {
	case *tg.UploadGetFileRequest, *tg.UploadSaveFilePartRequest, *tg.UploadSaveBigFilePartRequest:
		return true
	}
	return false
}

// fileFloodMiddleware holds file requests back while a flood wait is active and
// records new flood waits as they appear.
func (c *Client) fileFloodMiddleware() Middleware {
	return MiddlewareFunc(func(next tg.Invoker) InvokeFunc {
		return func(ctx context.Context, input bin.Encoder, output bin.Decoder) error {
			file := isFileRequest(input)
			if file {
				if err := c.fileFlood.wait(ctx); err != nil {
					return err
				}
			}
			err := next.Invoke(ctx, input, output)
			if file && err != nil {
				if d, ok := tgerr.AsFloodWait(err); ok {
					c.fileFlood.block(d)
				}
			}
			return err
		}
	})
}
