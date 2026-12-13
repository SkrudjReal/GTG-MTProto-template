package vault

import (
	"crypto/sha256"
	"path/filepath"
	"testing"

	"github.com/i-execute/GTG/session"
)

func TestAcquireDoesNotCollideWithGTGStoreLock(t *testing.T) {
	vaultPath := filepath.Join(t.TempDir(), "primary.bin")
	lock, err := Acquire(vaultPath)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer func() { _ = lock.Release() }()

	if _, err := Acquire(vaultPath); err == nil {
		t.Fatalf("expected second Acquire to fail while lock held")
	}

	sum := sha256.Sum256([]byte("test-key"))
	cred, err := session.NewMachineCredential(sum[:], []byte("primary"))
	if err != nil {
		t.Fatalf("NewMachineCredential: %v", err)
	}
	defer cred.Destroy()

	store := session.NewStore()
	defer store.Destroy()
	acc := session.Account{
		Kind:    session.UserAccount,
		DCID:    2,
		DCs:     session.ProductionDCs(),
		AuthKey: make([]byte, 256),
		APIID:   12345,
		Updates: session.Updates{Channels: make(map[int64]int32)},
	}
	if err := store.Put("primary", acc); err != nil {
		t.Fatalf("store.Put: %v", err)
	}
	if err := session.SaveFile(vaultPath, store, cred); err != nil {
		t.Fatalf("session.SaveFile failed while vault lock held: %v", err)
	}
	loaded, err := session.LoadFile(vaultPath, cred)
	if err != nil {
		t.Fatalf("session.LoadFile failed while vault lock held: %v", err)
	}
	loaded.Destroy()
}
