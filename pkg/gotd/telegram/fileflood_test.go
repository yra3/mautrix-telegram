package telegram

import (
	"context"
	"testing"
	"time"
)

func TestFileFloodGateBlocks(t *testing.T) {
	var g fileFloodGate
	if left := g.blockedFor(); left != 0 {
		t.Fatalf("fresh gate is closed for %s", left)
	}
	g.block(200 * time.Millisecond)
	if left := g.blockedFor(); left <= 0 {
		t.Fatal("gate did not close after a flood wait")
	}
	start := time.Now()
	if err := g.wait(context.Background()); err != nil {
		t.Fatalf("wait failed: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 200*time.Millisecond {
		t.Fatalf("wait returned too early: %s", elapsed)
	}
	if left := g.blockedFor(); left != 0 {
		t.Fatalf("gate still closed: %s", left)
	}
}

func TestFileFloodGateKeepsLongest(t *testing.T) {
	var g fileFloodGate
	g.block(50 * time.Millisecond)
	g.block(10 * time.Second)
	if left := g.blockedFor(); left < 9*time.Second {
		t.Fatalf("longer wait was overwritten: %s", left)
	}
}

func TestFileFloodGateHonoursContext(t *testing.T) {
	var g fileFloodGate
	g.block(10 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := g.wait(ctx); err == nil {
		t.Fatal("expected context error")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("wait ignored context cancellation: %s", elapsed)
	}
}
