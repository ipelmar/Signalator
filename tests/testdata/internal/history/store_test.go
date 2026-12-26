package history

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestConversationHistoryPersistsByContact(t *testing.T) {
	contactID := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	directory := filepath.Join(t.TempDir(), "history")
	store := NewStore(directory)
	if err := store.Append(contactID, "you", "hello"); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(contactID, "them", "hi back"); err != nil {
		t.Fatal(err)
	}

	reopened := NewStore(directory)
	messages, err := reopened.List(contactID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[0].Direction != "you" || messages[0].Text != "hello" || messages[1].Direction != "them" || messages[1].Text != "hi back" {
		t.Fatalf("unexpected conversation history: %+v", messages)
	}
	information, err := os.Stat(filepath.Join(directory, contactID+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if information.Mode().Perm() != 0600 {
		t.Fatalf("history file mode is %o", information.Mode().Perm())
	}
}

func TestConversationHistoryRejectsInvalidEntries(t *testing.T) {
	store := NewStore(t.TempDir())
	contactID := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	if err := store.Append(contactID, "unknown", "message"); err == nil {
		t.Fatal("accepted invalid message direction")
	}
	if _, err := store.List("../other"); err == nil {
		t.Fatal("accepted invalid contact ID")
	}
}
