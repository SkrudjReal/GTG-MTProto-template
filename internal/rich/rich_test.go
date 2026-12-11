package rich_test

import (
	"testing"

	"github.com/SkrudjReal/gtg-mtproto-template/internal/rich"
	"github.com/i-execute/GTG/schema"
	"github.com/i-execute/GTG/tl"
)

func TestUserbotRichMessageEncodesAgainstLayer236(t *testing.T) {
	codec := schema.Builtin()

	rm := rich.NewMessage().
		Title(rich.Emoji(rich.Icons.Sparkle), rich.Plain(" Multi-Account Userbot")).
		Thinking(rich.Plain("Streaming AI draft reasoning...")).
		Paragraph(rich.Bold(rich.Plain("Pool status")), rich.Plain(": online "), rich.Date(1776000000, "now", true, false, false)).
		Paragraph(rich.Plain("TON: "), rich.TonAddress("EQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAM9c")).
		Table("Pool", true, true, true, [][]rich.TableCell{
			{{Text: rich.Bold(rich.Plain("Account")), Header: true}, {Text: rich.Bold(rich.Plain("State")), Header: true}},
			{{Text: rich.Code(rich.Plain("acc-1"))}, {Text: rich.Plain("online")}},
		}).
		Blockquote(true, rich.Plain("Details"), rich.Code(rich.Plain(".status"))).
		List(rich.Concat(rich.Emoji(rich.Icons.Check), rich.Plain(" acc-1 online"))).
		FallbackHTML(rich.Icons.Sparkle.HTML() + " <b>Multi-Account Userbot</b>")

	text, ents, err := rm.FallbackText()
	if err != nil || text == "" || len(ents) == 0 {
		t.Fatalf("unexpected fallback parse: text=%q ents=%d err=%v", text, len(ents), err)
	}

	req := tl.Dynamic{
		Name: "messages.sendMessage",
		Fields: map[string]any{
			"flags":        int32((1 << 3) | (1 << 23)),
			"peer":         tl.Dynamic{Name: "inputPeerSelf", Fields: map[string]any{}},
			"message":      text,
			"entities":     ents,
			"random_id":    int64(777),
			"rich_message": rm.BuildTL(),
		},
	}
	if _, err := codec.Encode(req); err != nil {
		t.Fatalf("Encode Layer 236 userbot RichMessage failed: %v", err)
	}

	draftReq := tl.Dynamic{
		Name: "messages.setTyping",
		Fields: map[string]any{
			"flags": int32(0),
			"peer":  tl.Dynamic{Name: "inputPeerSelf", Fields: map[string]any{}},
			"action": tl.Dynamic{
				Name: "inputSendMessageRichMessageDraftAction",
				Fields: map[string]any{
					"flags":        int32((1 << 0) | (1 << 1)),
					"can_stop":     true,
					"keep_on_stop": true,
					"random_id":    int64(888),
					"rich_message": rm.BuildTL(),
				},
			},
		},
	}
	if _, err := codec.Encode(draftReq); err != nil {
		t.Fatalf("Encode Layer 236 RichMessage draft action failed: %v", err)
	}
}
