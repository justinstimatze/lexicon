package main

import (
	"strings"
	"testing"
	"time"
)

func TestPendingInjection_DeliveredOnce(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := writePendingInjection("sess-1", "why do teams stop arguing", "atom text"); err != nil {
		t.Fatal(err)
	}
	p, ok := takePendingInjection("sess-1", time.Hour, time.Now().UTC())
	if !ok || p.Context != "atom text" {
		t.Fatalf("first take: ok=%v p=%+v", ok, p)
	}
	if _, ok := takePendingInjection("sess-1", time.Hour, time.Now().UTC()); ok {
		t.Fatal("second take should find nothing")
	}
	if !strings.Contains(formatDelivered(p), "previous message") {
		t.Errorf("delivered text should say it is about the previous message: %q", formatDelivered(p))
	}
}

func TestPendingInjection_NewestWins(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_ = writePendingInjection("sess-1", "first", "old match")
	_ = writePendingInjection("sess-1", "second", "new match")
	p, ok := takePendingInjection("sess-1", time.Hour, time.Now().UTC())
	if !ok || p.Context != "new match" {
		t.Fatalf("want newest match, got ok=%v p=%+v", ok, p)
	}
}

func TestPendingInjection_StaleDropped(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_ = writePendingInjection("sess-1", "p", "match")
	if _, ok := takePendingInjection("sess-1", time.Minute, time.Now().UTC().Add(2*time.Minute)); ok {
		t.Fatal("a match older than maxAge must not be delivered")
	}
	if _, ok := takePendingInjection("sess-1", time.Hour, time.Now().UTC()); ok {
		t.Fatal("a dropped stale match must also be removed")
	}
}

func TestPendingInjection_SessionsIsolatedAndIDsSanitized(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_ = writePendingInjection("sess-a", "p", "for a")
	if _, ok := takePendingInjection("sess-b", time.Hour, time.Now().UTC()); ok {
		t.Fatal("session b must not receive session a's match")
	}
	if err := writePendingInjection("../escape", "p", "x"); err == nil {
		t.Fatal("a session id with a path separator must be refused")
	}
}
