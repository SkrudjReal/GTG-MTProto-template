package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/i-execute/GTG/session"
)

// cmd/login imports a Telethon StringSession into an encrypted GTG vault for
// a named account referenced in accounts.yaml.
func main() {
	accountID := flag.String("account", "acc1", "account id matching accounts.yaml")
	sessionName := flag.String("session-name", "", "session key inside vault (defaults to -account)")
	vaultPath := flag.String("vault", "./data/acc1.bin", "output encrypted vault file path")
	vaultKey := flag.String("vault-key", "", "vault passphrase (or TG_API_HASH if omitted)")
	apiID := flag.Int("api-id", 0, "Telegram API ID (used for Telethon sessions)")
	format := flag.String("format", "telethon", "session string format: telethon | pyrogram")
	stringSessionFile := flag.String("stringsession-file", "", "path to file containing a Telethon or Pyrogram StringSession")
	flag.Parse()

	if *stringSessionFile == "" {
		fmt.Fprintln(os.Stderr, "usage: login -account acc1 -vault ./data/acc1.bin -vault-key <secret> -format telethon|pyrogram -api-id 123456 -stringsession-file ./session.txt")
		os.Exit(2)
	}
	name := *sessionName
	if name == "" {
		name = *accountID
	}
	raw, err := os.ReadFile(*stringSessionFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read stringsession: %v\n", err)
		os.Exit(1)
	}
	trimmed := strings.TrimSpace(string(raw))
	var account session.Account
	switch strings.ToLower(*format) {
	case "pyrogram":
		account, err = session.ParsePyrogram(trimmed)
	default:
		account, err = session.ImportTelethon(trimmed, int32(*apiID), nil)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse %s stringsession: %v\n", *format, err)
		os.Exit(1)
	}
	defer account.Destroy()

	seed := *vaultKey
	if seed == "" {
		seed = os.Getenv("TG_API_HASH")
	}
	sum := sha256.Sum256([]byte("gtg-mtproto-template-vault\x00" + seed))
	cred, err := session.NewMachineCredential(sum[:], []byte(*accountID))
	if err != nil {
		fmt.Fprintf(os.Stderr, "credential: %v\n", err)
		os.Exit(1)
	}
	defer cred.Destroy()

	if err := os.MkdirAll(filepath.Dir(*vaultPath), 0o700); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}
	store := session.NewStore()
	defer store.Destroy()
	if err := store.Put(name, account); err != nil {
		fmt.Fprintf(os.Stderr, "store.Put: %v\n", err)
		os.Exit(1)
	}
	if err := session.SaveFile(*vaultPath, store, cred); err != nil {
		fmt.Fprintf(os.Stderr, "save vault: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("imported session %q (dc=%d) into %s\n", name, account.DCID, *vaultPath)
}
