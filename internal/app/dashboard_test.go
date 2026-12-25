package app

import (
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
)

func TestDashboardSessionUsesContactForRingAndInviteForJoin(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "bettor.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	requests := make(chan fakeRelaytorRequest, 2)
	serverErrors := make(chan error, 1)
	go func() {
		for range 2 {
			connection, err := listener.Accept()
			if err != nil {
				serverErrors <- err
				return
			}
			var request fakeRelaytorRequest
			err = json.NewDecoder(connection).Decode(&request)
			if err != nil {
				connection.Close()
				serverErrors <- err
				return
			}
			requests <- request
			encoder := json.NewEncoder(connection)
			_ = encoder.Encode(fakeRelaytorEvent{Version: fakeRelaytorAPIVersion, Type: "waiting", Text: "building"})
			_ = encoder.Encode(fakeRelaytorEvent{Version: fakeRelaytorAPIVersion, Type: "connected", Peer: contactIDForTest})
			connection.Close()
		}
	}()

	model := dashboardModel{ctx: context.Background(), socket: socket, input: textinput.New(), page: pageChat}
	contactID := contactIDForTest
	invite := fakeInvite()

	for _, testCase := range []struct {
		action  string
		value   string
		contact string
		invite  string
	}{
		{action: "ring", value: contactID, contact: contactID},
		{action: "join", value: invite, invite: invite},
	} {
		progress := make(chan string, 8)
		message, ok := model.startSession(context.Background(), testCase.action, testCase.value, progress)().(dashboardSessionStartMsg)
		if !ok || message.err != nil || message.session == nil {
			t.Fatalf("start %s session: %+v", testCase.action, message)
		}
		if testCase.action == "ring" {
			updated, _ := model.Update(message)
			model = updated.(dashboardModel)
			if !model.input.Focused() {
				t.Fatal("chat input was not focused after starting a ring")
			}
			model.closeChat()
		} else {
			message.session.Close()
		}
		request := <-requests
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

const contactIDForTest = "QkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkI"

func TestDashboardIgnoresReadErrorAfterClosingChat(t *testing.T) {
	model := dashboardModel{page: pageHome, notice: "Chat closed."}
	updated, _ := model.Update(dashboardSessionEventMsg{err: context.Canceled})
	model = updated.(dashboardModel)
	if model.notice != "Chat closed." || model.page != pageHome {
		t.Fatalf("late read error changed the closed chat state: page=%d notice=%q", model.page, model.notice)
	}
}
