package supervisor

import (
	"io"
	"log/slog"
	"testing"

	"github.com/i-execute/GTG-MTProto-template/internal/config"
	"github.com/i-execute/GTG/tl"
)

func TestExtractEnvelopesShortMessagesAndSelfPeer(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	w := NewAccountWorker(config.AccountConfig{ID: "primary", CommandPrefix: "."}, log, nil, make(chan *Envelope, 4))
	w.mu.Lock()
	w.selfID = 100001
	w.mu.Unlock()

	peer, ok := w.resolvePeer(100001)
	if !ok || peer.Name != "inputPeerSelf" {
		t.Fatalf("expected inputPeerSelf, got ok=%v peer=%+v", ok, peer)
	}

	envs := w.extractEnvelopes(tl.Dynamic{
		Name: "updateShortMessage",
		Fields: map[string]any{
			"out":     true,
			"id":      int32(42),
			"user_id": int64(100001),
			"message": ".status",
		},
	})
	if len(envs) != 1 {
		t.Fatalf("expected 1 envelope, got %d", len(envs))
	}
	if !envs[0].Outgoing || envs[0].ChatID != 100001 || envs[0].UserID != 100001 || envs[0].MessageID != 42 || envs[0].Text != ".status" {
		t.Fatalf("unexpected short message envelope: %+v", envs[0])
	}

	chatEnvs := w.extractEnvelopes(tl.Dynamic{
		Name: "updateShortChatMessage",
		Fields: map[string]any{
			"out":     true,
			"id":      int32(99),
			"chat_id": int64(555001),
			"from_id": int64(100001),
			"message": ".help",
		},
	})
	if len(chatEnvs) != 1 || chatEnvs[0].ChatID != 555001 || chatEnvs[0].UserID != 100001 || chatEnvs[0].Text != ".help" {
		t.Fatalf("unexpected short chat envelope: %+v", chatEnvs)
	}

	upgraded := w.upgradeMentionEntities([]any{
		tl.Dynamic{
			Name:   "messageEntityMentionName",
			Fields: map[string]any{"offset": int32(0), "length": int32(5), "user_id": int64(100001)},
		},
	})
	ent := upgraded[0].(tl.Dynamic)
	if ent.Name != "inputMessageEntityMentionName" {
		t.Fatalf("expected inputMessageEntityMentionName, got %+v", ent)
	}
	iu := ent.Fields["user_id"].(tl.Dynamic)
	if iu.Name != "inputUserSelf" {
		t.Fatalf("expected inputUserSelf, got %+v", iu)
	}
}
