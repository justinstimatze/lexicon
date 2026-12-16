package main

// Deferred delivery for the UserPromptSubmit hook.
//
// Run synchronously, `lexicon hook` puts element loading, the ollama embed and
// the Haiku lens on the prompt's critical path, several seconds per prompt. The
// deferred pair takes that path off it:
//
//	UserPromptSubmit, async:  lexicon hook --defer   (computes, writes a pending file)
//	UserPromptSubmit, sync:   lexicon deliver        (prints the pending file, if any)
//
// A match therefore lands one prompt late, labeled as being about the previous
// message. Only the newest pending match per session is kept. One older than
// LEXICON_DELIVER_MAX_AGE_MS (default 30 min) is discarded at delivery.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type pendingInjection struct {
	Ts            time.Time `json:"ts"`
	PromptSnippet string    `json:"prompt_snippet"`
	Context       string    `json:"context"`
}

var sessionIDSafe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func pendingPath(sessionID string) (string, bool) {
	if !sessionIDSafe.MatchString(sessionID) {
		return "", false
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(home, ".claude", "lexicon", "pending", sessionID+".json"), true
}

// writePendingInjection stores a computed injection for the session's next
// prompt. Write-then-rename, so deliver never reads a half-written file.
func writePendingInjection(sessionID, prompt, context string) error {
	path, ok := pendingPath(sessionID)
	if !ok {
		return os.ErrInvalid
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(pendingInjection{
		Ts:            time.Now().UTC(),
		PromptSnippet: snippet(prompt, 80),
		Context:       context,
	})
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// takePendingInjection claims the session's pending injection and removes it,
// so each match is delivered at most once.
func takePendingInjection(sessionID string, maxAge time.Duration, now time.Time) (pendingInjection, bool) {
	var p pendingInjection
	path, ok := pendingPath(sessionID)
	if !ok {
		return p, false
	}
	claimed := path + ".taking"
	if err := os.Rename(path, claimed); err != nil {
		return p, false
	}
	defer os.Remove(claimed)
	data, err := os.ReadFile(claimed)
	if err != nil || json.Unmarshal(data, &p) != nil || p.Context == "" {
		return p, false
	}
	if now.Sub(p.Ts) > maxAge {
		hookLog("deliver", "dropped stale match from %s", p.Ts.Format(time.RFC3339))
		return p, false
	}
	return p, true
}

func resolveDeliverMaxAge() time.Duration {
	if v := os.Getenv("LEXICON_DELIVER_MAX_AGE_MS"); v != "" {
		if ms, err := strconv.Atoi(v); err == nil && ms > 0 {
			return time.Duration(ms) * time.Millisecond
		}
	}
	return 30 * time.Minute
}

func formatDelivered(p pendingInjection) string {
	return "lexicon (matched on your previous message, \"" + p.PromptSnippet + "\"):\n\n" + p.Context
}

// cmdDeliver is the fast synchronous half: no element load, no embed, no lens.
func cmdDeliver(args []string) {
	if os.Getenv("LEXICON_SKIP") == "1" {
		return
	}
	var in hookInput
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
		hookLog("deliver", "stdin decode: %s", err)
		return
	}
	if notice := takeDegradedNotice(in.SessionID); notice != "" {
		// The person sees it too: an outage told only to the model ran for
		// nine days in December 2026 before anyone noticed.
		emitHookResponseWithMessage(notice, notice)
		return
	}
	p, ok := takePendingInjection(in.SessionID, resolveDeliverMaxAge(), time.Now().UTC())
	if !ok {
		return
	}
	emitHookResponse(formatDelivered(p))
}

// degradedState records that `hook --defer` paused matching for a
// session, and whether `deliver` has said so yet. It lives beside the
// pending file. The hook removes it as soon as the lens runs normally.
type degradedState struct {
	Since    time.Time `json:"since"`
	Reason   string    `json:"reason"`
	Notified bool      `json:"notified"`
}

func degradedPath(sessionID string) (string, bool) {
	p, ok := pendingPath(sessionID)
	if !ok {
		return "", false
	}
	return strings.TrimSuffix(p, ".json") + ".degraded.json", true
}

// markDegraded records a paused match. An existing record keeps its
// original start time and notified flag, so a long outage is announced
// once, dated from when it began.
func markDegraded(sessionID, reason string, now time.Time) error {
	path, ok := degradedPath(sessionID)
	if !ok {
		return os.ErrInvalid
	}
	st := degradedState{Since: now.UTC(), Reason: reason}
	if data, err := os.ReadFile(path); err == nil {
		var old degradedState
		if json.Unmarshal(data, &old) == nil && !old.Since.IsZero() {
			st.Since, st.Notified = old.Since, old.Notified
		}
	}
	return writeJSONAtomic(path, st)
}

func clearDegraded(sessionID string) {
	if path, ok := degradedPath(sessionID); ok {
		_ = os.Remove(path)
	}
}

// takeDegradedNotice returns the one-line notice for a paused session the
// first time it is asked, and "" afterwards until the pause clears.
func takeDegradedNotice(sessionID string) string {
	path, ok := degradedPath(sessionID)
	if !ok {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var st degradedState
	if json.Unmarshal(data, &st) != nil || st.Notified {
		return ""
	}
	st.Notified = true
	if err := writeJSONAtomic(path, st); err != nil {
		return ""
	}
	return formatDegradedNotice(st)
}

func formatDegradedNotice(st degradedState) string {
	return "lexicon: pattern matching is paused for this session since " +
		st.Since.Local().Format("15:04") + ": " + st.Reason +
		". Patterns will appear again once it recovers; nothing else is needed."
}

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
