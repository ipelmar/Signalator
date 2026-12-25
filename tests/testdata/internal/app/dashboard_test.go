package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
)

func TestDashboardRejectsInvalidSessionInputs(t *testing.T) {
	model := dashboardModel{ctx: context.Background(), socket: filepath.Join(t.TempDir(), "missing.sock"), input: textinput.New(), page: pageChat}
	for _, action := range []string{"ring", "join"} {
		progress := make(chan string, 8)
		message := model.startSession(context.Background(), action, "invalid", progress)().(dashboardSessionStartMsg)
		if message.err == nil || message.session != nil {
			t.Fatalf("invalid %s accepted", action)
		}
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
