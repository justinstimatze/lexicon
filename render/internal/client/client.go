// Package client wraps the Anthropic Go SDK behind a small interface
// so test code can substitute a fake without importing the real
// SDK's types.
//
// The interface is deliberately minimal: one method, mirroring
// anthropic.Messages.New, parameterized only by the fields lexicon's
// narrative renderer actually uses. Adding fields (e.g., for a future
// streaming mode) means widening this interface, not the consumer's
// imports.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// Model is the canonical render-function model id (used by narrative,
// introspection, etc — quality-sensitive paths). Pinned here so per-mode
// renderers don't each pick a different one.
const Model = "claude-sonnet-5-6"

// LensModel is the fast/cheap model used by the production hook's lens
// layer. Latency-sensitive (sub-second on every UserPromptSubmit), so
// Haiku not Sonnet. V12: added when the lens layer was wired in to fix
// token-collision noise per fires-jsonl-analysis-pass-1.md.
const LensModel = "claude-haiku-5-5"

// MessageRequest is what render modes hand to a Client. Model is
// optional — empty defaults to Model (Sonnet). Set to LensModel for
// the hook's filter call.
//
// CachedSystem is V13: when non-empty, sent as a SECOND system block
// with cache_control: ephemeral (5min TTL). Use for large static
// content (e.g., the lens elements index) so subsequent calls within
// the TTL pay cache-read price (~10% of input) instead of full input.
// The block goes at the end so the cache prefix covers System +
// CachedSystem together. Anthropic requires the cached block to be
// at least ~1024 tokens; smaller blocks silently won't cache.
type MessageRequest struct {
	System       string
	CachedSystem string
	UserText     string
	MaxTokens    int
	Model        string
	// Tool, when set, forces the reply through one tool call whose input
	// the API holds to Tool's schema (strict tool use). The answer then
	// arrives as MessageResponse.ToolInput, never as prose the caller has
	// to dig JSON out of. Only use it with a model whose thinking is off:
	// a forced tool_choice is rejected when thinking is on.
	Tool *ToolSpec
}

// ToolSpec is a single forced tool: its name, what it is for, and the
// JSON Schema of its input (an object; every property listed in Required).
type ToolSpec struct {
	Name        string
	Description string
	Properties  map[string]any
	Required    []string
}

// MessageResponse is the small slice of the SDK response lexicon
// surfaces. Text is the first text block content; token counts
// populate the --why introspection trace and `lexicon doctor`'s exact
// cost rollup. CacheReadTokens / CacheCreationTokens are the V13
// prompt-cache accounting (zero when no caching is in play).
type MessageResponse struct {
	Text                string
	ToolInput           string // the forced tool call's input JSON, when MessageRequest.Tool was set
	InputTokens         int64
	OutputTokens        int64
	CacheReadTokens     int64
	CacheCreationTokens int64
}

// Client is the interface render modes consume. Production code uses
// New(); test code substitutes a fake.
type Client interface {
	CreateMessage(ctx context.Context, req MessageRequest) (MessageResponse, error)
}

type sdkClient struct {
	inner *anthropic.Client
}

// New returns a real Anthropic client wired with the API key from
// ANTHROPIC_API_KEY. The .env loader runs in main() before this is
// called; we don't reach into the filesystem here.
func New() (Client, error) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		return nil, errors.New(
			"ANTHROPIC_API_KEY not set. Easiest path: edit render/.env " +
				"(gitignored) and add ANTHROPIC_API_KEY=sk-ant-... " +
				"— see render/.env.example for shape",
		)
	}
	// hardHTTPTimeout is a backstop independent of the ctx callers pass to
	// CreateMessage. The lens layer's own budgets are 8s inner (lens.go's
	// DefaultTimeout) / 12s outer (cmd_hook.go's lensBudget) — both meant
	// to be the binding constraint in the normal case. This exists for
	// when they aren't: fires.jsonl history has a real lens call clocking
	// 309124ms (5.15min) despite that 12s backstop, which only ctx
	// composition enforced — this adds a second, client-level mechanism
	// that doesn't depend on cancellation propagating correctly through
	// the SDK's retry logic to catch it.
	const hardHTTPTimeout = 20 * time.Second
	c := anthropic.NewClient(
		option.WithAPIKey(key),
		option.WithHTTPClient(&http.Client{Timeout: hardHTTPTimeout}),
	)
	return &sdkClient{inner: &c}, nil
}

func (s *sdkClient) CreateMessage(ctx context.Context, req MessageRequest) (MessageResponse, error) {
	resp, err := s.inner.Messages.New(ctx, buildParams(req))
	if err != nil {
		return MessageResponse{}, fmt.Errorf("client: anthropic: %w", err)
	}
	var text, toolInput string
	for _, block := range resp.Content {
		switch {
		case block.Type == "text" && text == "":
			text = block.Text
		case block.Type == "tool_use" && req.Tool != nil && block.Name == req.Tool.Name && toolInput == "":
			toolInput = string(block.Input)
		}
	}
	switch {
	case req.Tool != nil && toolInput == "":
		return MessageResponse{}, fmt.Errorf("client: anthropic response had no %s tool call (stop_reason %s)", req.Tool.Name, resp.StopReason)
	case req.Tool == nil && text == "":
		return MessageResponse{}, errors.New("client: anthropic response had no text block")
	}
	return MessageResponse{
		Text:                text,
		ToolInput:           toolInput,
		InputTokens:         resp.Usage.InputTokens,
		OutputTokens:        resp.Usage.OutputTokens,
		CacheReadTokens:     resp.Usage.CacheReadInputTokens,
		CacheCreationTokens: resp.Usage.CacheCreationInputTokens,
	}, nil
}

// LoadDotEnv reads KEY=VALUE pairs from .env and sets them in the
// process environment if not already set. Tiny inline implementation —
// no godotenv dep for this trivial format.
func LoadDotEnv(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("client: read %s: %w", path, err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
	return nil
}

// buildParams turns a MessageRequest into the SDK request.
func buildParams(req MessageRequest) anthropic.MessageNewParams {
	max := int64(req.MaxTokens)
	if max == 0 {
		max = 1024
	}
	model := req.Model
	if model == "" {
		model = Model
	}
	systemBlocks := []anthropic.TextBlockParam{
		{Text: req.System},
	}
	if req.CachedSystem != "" {
		// Second block carries cache_control: ephemeral. Anthropic caches
		// the prefix UP TO this block, so [System + CachedSystem] all gets
		// cached together. Subsequent calls within the 5min TTL with the
		// same prefix pay cache-read price (~10% of input).
		systemBlocks = append(systemBlocks, anthropic.TextBlockParam{
			Text:         req.CachedSystem,
			CacheControl: anthropic.NewCacheControlEphemeralParam(),
		})
	}
	p := anthropic.MessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: max,
		System:    systemBlocks,
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(req.UserText)),
		},
	}
	if t := req.Tool; t != nil {
		p.Tools = []anthropic.ToolUnionParam{{OfTool: &anthropic.ToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			Strict:      anthropic.Bool(true),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties:  t.Properties,
				Required:    t.Required,
				ExtraFields: map[string]any{"additionalProperties": false},
			},
		}}}
		p.ToolChoice = anthropic.ToolChoiceParamOfTool(t.Name)
	}
	quietThinking(model, &p)
	return p
}

// thinkingHeadroom keeps a low-effort thinking block from using up a small
// max_tokens. It raises a cap; unused tokens cost nothing.
const thinkingHeadroom = 1024

// quietThinking turns thinking off where the model allows it. The 5.5
// models run adaptive thinking when the field is absent, which spends a
// small max_tokens budget and adds latency to the hook's lens call.
// Sonnet 5.5 returns a 400 for "disabled" and takes "between_tools"
// instead; this SDK version has no type for it, so it goes in as an
// extra field. Older models get no field.
//
// Sonnet 5.6 returns a 400 for both, so it runs at low effort, with
// thinkingHeadroom added to max_tokens because it can still think.
func quietThinking(model string, p *anthropic.MessageNewParams) {
	switch {
	case strings.HasPrefix(model, "claude-sonnet-5-6"):
		p.OutputConfig.Effort = anthropic.OutputConfigEffortLow
		p.MaxTokens += thinkingHeadroom
	case strings.HasPrefix(model, "claude-sonnet-5-5"):
		p.SetExtraFields(map[string]any{"thinking": map[string]any{"type": "between_tools"}})
	case strings.HasPrefix(model, "claude-haiku-5-5"), strings.HasPrefix(model, "claude-sonnet-5"):
		p.Thinking = anthropic.ThinkingConfigParamUnion{OfDisabled: &anthropic.ThinkingConfigDisabledParam{}}
	}
}
