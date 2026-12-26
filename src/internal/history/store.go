package history

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ipelmar/Routor/src/internal/contacts"
)

type Message struct {
	Time      time.Time `json:"time"`
	Direction string    `json:"direction"`
	Text      string    `json:"text"`
}

type Store struct {
	Directory string
	mutex     *sync.Mutex
}

func NewStore(directory string) Store {
	return Store{Directory: directory, mutex: &sync.Mutex{}}
}

func (store Store) Append(contactID, direction, text string) error {
	if !contacts.ValidID(contactID) {
		return errors.New("invalid Relaytor contact ID")
	}
	if direction != "you" && direction != "them" {
		return errors.New("invalid message direction")
	}
	encoded, err := json.Marshal(Message{Time: time.Now().UTC(), Direction: direction, Text: text})
	if err != nil {
		return err
	}
	store.lock()
	defer store.unlock()
	if err := os.MkdirAll(store.Directory, 0700); err != nil {
		return err
	}
	path := filepath.Join(store.Directory, contactID+".jsonl")
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		return err
	}
	encoded = append(encoded, '\n')
	written, writeError := file.Write(encoded)
	if writeError == nil && written != len(encoded) {
		writeError = io.ErrShortWrite
	}
	syncError := file.Sync()
	closeError := file.Close()
	return errors.Join(writeError, syncError, closeError)
}

func (store Store) List(contactID string) ([]Message, error) {
	if !contacts.ValidID(contactID) {
		return nil, errors.New("invalid Relaytor contact ID")
	}
	store.lock()
	defer store.unlock()
	file, err := os.Open(filepath.Join(store.Directory, contactID+".jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	messages := make([]Message, 0)
	decoder := json.NewDecoder(file)
	for {
		var message Message
		if err := decoder.Decode(&message); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if message.Direction != "you" && message.Direction != "them" {
			return nil, errors.New("invalid conversation history entry")
		}
		messages = append(messages, message)
	}
	return messages, nil
}

func (store Store) lock() {
	if store.mutex != nil {
		store.mutex.Lock()
	}
}

func (store Store) unlock() {
	if store.mutex != nil {
		store.mutex.Unlock()
	}
}
