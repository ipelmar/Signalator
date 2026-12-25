package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ipelmar/Signalator/internal/api"
)

func TestDashboardSessionUsesContactForRingAndInviteForJoin(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "bettor.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	requests := make(chan api.Request, 2)
	serverErrors := make(chan error, 1)
	go func() {
		for range 2 {
			connection, err := listener.Accept()
			if err != nil {
				serverErrors <- err
				return
			}
			var request api.Request
			err = json.NewDecoder(connection).Decode(&request)
			connection.Close()
			if err != nil {
				serverErrors <- err
				return
			}
			requests <- request
		}
	}()

	model := dashboardModel{ctx: context.Background(), socket: socket}
	contactID := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("a", 32)))
	invite := "relaytor1-" + strings.Repeat("B", 128)

	for _, testCase := range []struct {
		action  string
		value   string
		contact string
		invite  string
	}{
		{action: "ring", value: contactID, contact: contactID},
		{action: "join", value: invite, invite: invite},
	} {
		message, ok := model.startSession(testCase.action, testCase.value)().(dashboardSessionStartMsg)
		if !ok || message.err != nil || message.client == nil {
			t.Fatalf("start %s session: %+v", testCase.action, message)
		}
		request := <-requests
		message.client.Close()
		if request.Action != testCase.action || request.Contact != testCase.contact || request.Invite != testCase.invite {
			t.Fatalf("%s request = %+v, want contact %q and invite %q", testCase.action, request, testCase.contact, testCase.invite)
		}
	}
	select {
	case err := <-serverErrors:
		t.Fatal(err)
	default:
	}
}
