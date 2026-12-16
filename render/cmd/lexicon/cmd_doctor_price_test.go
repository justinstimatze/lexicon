package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Spend is priced at the lens model's own rates. One call of 1M input and
// 1M output tokens at Haiku 5.5 is $0.60; at the Haiku 4.5 rates the doctor
// used to apply it would read $6.00.
func TestEstimateCostUsesLensModelPrices(t *testing.T) {
	p := filepath.Join(t.TempDir(), "metrics.jsonl")
	ts := time.Now().UTC().Format(time.RFC3339Nano)
	os.WriteFile(p, []byte(`{"ts":"`+ts+`","outcome":"fire","lens_called":true,"input_tokens":1000000,"output_tokens":1000000}`+"\n"), 0o600)
	got := estimateCost(p, time.Hour)
	if !got.USDExact || math.Abs(got.USD-0.60) > 1e-9 {
		t.Fatalf("USD = %v exact=%v (%s), want 0.60", got.USD, got.USDExact, got.Note)
	}
}

// Skipped prompts and gate misses never call the lens, so they must not
// count toward "lens disabled".
func TestSkippedTurnsDoNotReadAsLensOutage(t *testing.T) {
	var s doctorStats
	s.Outcomes = map[string]int{}
	recs := []metricsRecord{
		{Outcome: "skipped-system-event"}, {Outcome: "skipped-chore"},
		{Outcome: "silence-threshold"}, {Outcome: "fire", LensCalled: true},
	}
	rollupMetrics(recs, &s)
	if s.LensTotal != 1 || s.LensCalledN != 1 {
		t.Fatalf("LensTotal=%d LensCalledN=%d, want 1 and 1", s.LensTotal, s.LensCalledN)
	}
}
