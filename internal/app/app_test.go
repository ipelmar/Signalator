package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ipelmar/Signalator/internal/api"
)

func TestContactAndInviteFile(t *testing.T) {
	data := t.TempDir()
	id := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	invite := "relaytor1-" + strings.Repeat("A", 128)
	socketDirectory, err := os.MkdirTemp("", "signalator-test.")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(socketDirectory) })
	socket := filepath.Join(socketDirectory, "node.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	requests := make(chan api.Request, 2)
	go func() {
		for range 2 {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			var request api.Request
			err = json.NewDecoder(conn).Decode(&request)
			if err == nil {
				requests <- request
				event := api.Event{Version: api.Version}
				if request.Action == "status" {
					event.Type = "status"
					event.Contact = id
					event.Ready = true
				} else {
					event.Type = "invite"
					event.Invite = invite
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
	if err := run("id"); err != nil || strings.TrimSpace(output.String()) != id {
		t.Fatalf("id produced %q, error %v", output.String(), err)
	}
	if request := <-requests; request.Version != api.Version || request.Action != "status" {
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
	if request := <-requests; request.Action != "invite" || request.Contact != id {
		t.Fatalf("nickname resolution returned unexpected request: %+v", request)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("invite mode = %o", info.Mode().Perm())
	}
	if got, err := readInvite(file); err != nil || got != invite {
		t.Fatalf("unexpected invite file: %v", err)
	}
	if err := writePrivateFile(file, invite); err == nil {
		t.Fatal("overwrote existing invite")
	}
}
