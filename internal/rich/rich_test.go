package rich_test

import (
	"testing"

	"github.com/i-execute/GTG-MTProto-template/internal/rich"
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

func TestUserbotEmbeddedEmojiCatalogAndWhiteIcons(t *testing.T) {
	cat := rich.DefaultCatalog()
	if cat.Len() < 1700 {
		t.Fatalf("expected 1748 embedded described emojis, got %d", cat.Len())
	}
	for _, icon := range []rich.CustomEmoji{
		rich.Icons.Sparkle, rich.Icons.Rocket, rich.Icons.Shield, rich.Icons.Terminal,
		rich.Icons.Group, rich.Icons.Check, rich.Icons.Warning, rich.Icons.Account,
		rich.Icons.Settings, rich.Icons.Refresh, rich.Icons.Back, rich.Icons.Wallet,
	} {
		entry, ok := cat.ByID(icon.ID)
		if !ok || !entry.TextColor || entry.Pack != "tgiosicons" {
			t.Fatalf("expected adaptive white tgiosicons for %d, got ok=%v entry=%+v", icon.ID, ok, entry)
		}
	}
	for _, q := range []string{"настройки", "обновить", "поиск", "оплата", "удалить"} {
		picked := rich.PickWhite(q)
		if entry, ok := cat.ByID(picked.ID); !ok || !entry.White {
			t.Fatalf("PickWhite(%q) failed: %+v", q, picked)
		}
	}
}

func TestUserbotParseHTMLBlockquoteTrailingNewlineRegression(t *testing.T) {
	src := "<b>📊 Статистика админов</b>\n\n<blockquote>1. <a href=\"tg://openmessage?user_id=777000\">Пользователь</a> — 15 сообщений\n2. Тест 🚀 — 10 сообщений\n</blockquote>"
	text, ents, err := rich.ParseHTML(src)
	if err != nil {
		t.Fatalf("ParseHTML failed: %v", err)
	}
	if len(text) == 0 || text[len(text)-1] == '\n' {
		t.Fatalf("expected trailing newline trimmed to avoid ENTITY_BOUNDS_INVALID, got %q", text)
	}
	var utf16Len int32
	for _, r := range text {
		if r > 0xffff {
			utf16Len += 2
		} else {
			utf16Len++
		}
	}
	for i, raw := range ents {
		ent := raw.(tl.Dynamic)
		off := ent.Fields["offset"].(int32)
		ln := ent.Fields["length"].(int32)
		if off < 0 || ln <= 0 || off+ln > utf16Len {
			t.Fatalf("entity[%d] (%s) out of bounds: off=%d len=%d utf16=%d", i, ent.Name, off, ln, utf16Len)
		}
	}
}
