package lens

import (
	"context"
	"testing"

	"github.com/justinstimatze/lexicon/render/internal/client"
	"github.com/justinstimatze/lexicon/render/internal/types"
)

type cannedClient struct {
	resp client.MessageResponse
	got  client.MessageRequest
}

func (c *cannedClient) CreateMessage(_ context.Context, req client.MessageRequest) (client.MessageResponse, error) {
	c.got = req
	return c.resp, nil
}

// The model sometimes answered the user's prompt in prose. With the forced
// tool, the picks come from the tool input and any prose is ignored.
func TestFilterReadsToolInputOverProse(t *testing.T) {
	pool := []*types.LexEntry{mkEntry("lex-aaaaa", "atomic", "active"), mkEntry("lex-bbbbb", "atomic", "active")}
	c := &cannedClient{resp: client.MessageResponse{
		Text:      "I can't act on this one. I don't have tools in this conversation.",
		ToolInput: `{"picks":[{"id":"lex-bbbbb","confidence":0.82,"suggested_mention":"m"}],"stuck_signal":false,"contradiction_signal":false,"contradiction_phrasing":""}`,
	}}
	res, err := Filter(context.Background(), "re-arm the dispatch watch", pool, c, false)
	if err != nil {
		t.Fatalf("Filter: %v", err)
	}
	if c.got.Tool == nil || c.got.Tool.Name != "record_picks" {
		t.Fatalf("request Tool = %+v, want record_picks", c.got.Tool)
	}
	if len(res.Entries) != 1 || res.Entries[0].ID != "lex-bbbbb" || res.Confidences["lex-bbbbb"] != 0.82 {
		t.Errorf("entries %v conf %v, want lex-bbbbb at 0.82", res.Entries, res.Confidences)
	}
}

func TestFilterEmptyPicksIsSilence(t *testing.T) {
	pool := []*types.LexEntry{mkEntry("lex-aaaaa", "atomic", "active")}
	c := &cannedClient{resp: client.MessageResponse{
		ToolInput: `{"picks":[],"stuck_signal":false,"contradiction_signal":false,"contradiction_phrasing":""}`,
	}}
	res, err := Filter(context.Background(), "ok", pool, c, false)
	if err != nil || len(res.Entries) != 0 {
		t.Errorf("entries %v err %v, want none and no error", res.Entries, err)
	}
}
