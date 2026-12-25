package contacts

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

var namePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,31}$`)

type Store struct{ Directory string }

type Contact struct{ Name, ID string }

func ValidID(id string) bool {
	bytes, err := base64.RawURLEncoding.Strict().DecodeString(id)
	return err == nil && len(id) == 43 && len(bytes) == 32 && [32]byte(bytes) != ([32]byte{})
}

func (store Store) List() ([]Contact, error) {
	entries, err := os.ReadDir(store.Directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result []Contact
	for _, entry := range entries {
		name := entry.Name()
		if filepath.Ext(name) != ".json" || !namePattern.MatchString(name[:len(name)-5]) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(store.Directory, name))
		if err != nil {
			return nil, err
		}
		var contact Contact
		if err := json.Unmarshal(data, &contact); err != nil || !ValidID(contact.ID) || contact.Name+".json" != name {
			return nil, fmt.Errorf("invalid contact file %s", name)
		}
		result = append(result, contact)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

func (store Store) Resolve(nameOrID string) (string, error) {
	if ValidID(nameOrID) {
		return nameOrID, nil
	}
	if !namePattern.MatchString(nameOrID) {
		return "", errors.New("invalid contact ID or nickname")
	}
	data, err := os.ReadFile(filepath.Join(store.Directory, nameOrID+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("unknown contact %q", nameOrID)
	}
	if err != nil {
		return "", err
	}
	var contact Contact
	if err := json.Unmarshal(data, &contact); err != nil || !ValidID(contact.ID) || contact.Name != nameOrID {
		return "", errors.New("invalid contact record")
	}
	return contact.ID, nil
}

// Add stores a contact without silently replacing an existing identity.
func (store Store) Add(contact Contact) error {
	if !namePattern.MatchString(contact.Name) || !ValidID(contact.ID) {
		return errors.New("invalid nickname or Relaytor contact ID")
	}
	if err := os.MkdirAll(store.Directory, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(store.Directory, ".contact-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	writeErr := json.NewEncoder(tmp).Encode(contact)
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	err = os.Link(tmp.Name(), filepath.Join(store.Directory, contact.Name+".json"))
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("contact %q already exists", contact.Name)
	}
	return err
}
