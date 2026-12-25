package app

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"github.com/ipelmar/Relaytor/src/relaytor"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fakeRelaytorAPIVersion = 3

type fakeRelaytorRequest struct {
	Version int    `json:"version"`
	Action  string `json:"action"`
	Contact string `json:"contact,omitempty"`
	Invite  string `json:"invite,omitempty"`
	Data    string `json:"data,omitempty"`
}

type fakeRelaytorEvent struct {
	Version int    `json:"version"`
	Type    string `json:"type"`
	Contact string `json:"contact,omitempty"`
	Peer    string `json:"peer,omitempty"`
	Invite  string `json:"invite,omitempty"`
	Text    string `json:"text,omitempty"`
	Ready   bool   `json:"ready,omitempty"`
}

func fakeInvite() string {
	value := append(bytes.Repeat([]byte{7}, 32), bytes.Repeat([]byte{8}, 32)...)
	value = append(value, bytes.Repeat([]byte{9}, 32)...)
	return "relaytor1-" + base64.RawURLEncoding.EncodeToString(value)
}

func TestContactAndInviteFile(t *testing.T) {
	data := t.TempDir()
	id := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{11}, 32))
	localID := base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	socketDirectory, err := os.MkdirTemp("", "signalator-test.")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(socketDirectory) })
	if err := os.WriteFile(filepath.Join(socketDirectory, "relaytor.seed"), key.Seed(), 0600); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(socketDirectory, "node.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	requests := make(chan fakeRelaytorRequest, 2)
	go func() {
		for range 1 {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			var request fakeRelaytorRequest
			err = json.NewDecoder(conn).Decode(&request)
			if err == nil {
				requests <- request
				event := fakeRelaytorEvent{Version: fakeRelaytorAPIVersion}
				if request.Action == "status" {
					event.Type = "status"
					event.Contact = id
					event.Ready = true
				} else {
					event.Type = "invite"
					event.Invite = fakeInvite()
				}
				_ = json.NewEncoder(conn).Encode(event)
			}
			conn.Close()
		}
	}()
	var output, diagnostics bytes.Buffer
	run := func(args ...string) error {
		output.Reset()
		return Run(context.Background(), append([]string{"-socket", socket, "-data", data}, args...), strings.NewReader(""), &output, &diagnostics)
	}
	if err := run("id"); err != nil || strings.TrimSpace(output.String()) != localID {
		t.Fatalf("id produced %q, error %v", output.String(), err)
	}
	if request := <-requests; request.Version != fakeRelaytorAPIVersion || request.Action != "status" {
		t.Fatalf("unexpected status request: %+v", request)
	}
	if err := run("contact", "add", "friend", id); err != nil {
		t.Fatal(err)
	}
	if err := run("contact", "add", "friend", id); err == nil {
		t.Fatal("replaced existing contact")
	}
	if err := run("contacts"); err != nil || !strings.Contains(output.String(), "friend\t"+id) {
		t.Fatalf("contacts produced %q, error %v", output.String(), err)
	}
	file := filepath.Join(data, "call.invite")
	if err := run("invite", "friend", file); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("invite mode = %o", info.Mode().Perm())
	}
	got, err := readInvite(file)
	if _, parseErr := relaytor.ParseInvite(got); err != nil || parseErr != nil {
		t.Fatalf("unexpected invite file: %v", err)
	}
	if err := writePrivateFile(file, got); err == nil {
		t.Fatal("overwrote existing invite")
	}
}
