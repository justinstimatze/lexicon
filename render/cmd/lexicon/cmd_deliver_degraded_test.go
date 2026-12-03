package main

import (
	"strings"
	"testing"
	"time"
)

func TestDegradedNoticeOncePerOutage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	start := time.Date(2026, 12, 2, 17, 44, 0, 0, time.Local)

	if got := takeDegradedNotice("s1"); got != "" {
		t.Fatalf("notice before any outage: %q", got)
	}
	if err := markDegraded("s1", "embedding host unreachable", start); err != nil {
		t.Fatal(err)
	}
	// A later failure in the same outage keeps the start time.
	if err := markDegraded("s1", "embedding host unreachable", start.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	got := takeDegradedNotice("s1")
	if !strings.Contains(got, "since 17:44") || !strings.Contains(got, "embedding host unreachable") {
		t.Fatalf("notice = %q, want the 17:44 start and the reason", got)
	}
	if again := takeDegradedNotice("s1"); again != "" {
		t.Fatalf("second notice in one outage: %q", again)
	}
	// Still down: no new notice.
	if err := markDegraded("s1", "embedding host unreachable", start.Add(20*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if again := takeDegradedNotice("s1"); again != "" {
		t.Fatalf("notice repeated while still down: %q", again)
	}
	// Recovery, then a new outage: announced again.
	clearDegraded("s1")
	if err := markDegraded("s1", "lens call failed", start.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := takeDegradedNotice("s1"); !strings.Contains(got, "lens call failed") {
		t.Fatalf("new outage notice = %q", got)
	}
	// Other sessions are unaffected.
	if got := takeDegradedNotice("s2"); got != "" {
		t.Fatalf("notice leaked to another session: %q", got)
	}
}
