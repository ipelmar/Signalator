package history

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestHistoryRecoversTornAppend(t *testing.T) {
	id := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	directory := t.TempDir()
	store := NewStore(directory)
	if err := store.Append(id, "you", "before"); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(directory, id+".jsonl"), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString("{")
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	messages, err := store.List(id)
	if err != nil || len(messages) != 1 {
		t.Fatalf("%v %v", messages, err)
	}
	if err := NewStore(directory).Append(id, "them", "after"); err != nil {
		t.Fatal(err)
	}
	messages, err = store.List(id)
	if err != nil || len(messages) != 2 || messages[1].Text != "after" {
		t.Fatalf("%v %v", messages, err)
	}
}
func TestIndependentHistoryStoresSerializeAppends(t *testing.T) {
	id := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	directory := t.TempDir()
	var workers sync.WaitGroup
	for i := 0; i < 8; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			store := NewStore(directory)
			for j := 0; j < 10; j++ {
				if err := store.Append(id, "you", "message"); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	workers.Wait()
	messages, err := NewStore(directory).List(id)
	if err != nil || len(messages) != 80 {
		t.Fatalf("messages=%d error=%v", len(messages), err)
	}
}
