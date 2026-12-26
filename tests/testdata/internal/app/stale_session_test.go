package app

import (
	"github.com/ipelmar/Relaytor/src/relaytor"
	"testing"
)

func TestOldSessionCannotAppendToNewConversation(t *testing.T) {
	oldSession := &relaytor.Session{}
	currentSession := &relaytor.Session{}
	model := dashboardModel{page: pageChat, client: currentSession, chatLines: []string{"current conversation"}}
	updated, command := model.Update(dashboardSessionEventMsg{session: oldSession, text: "old message"})
	result := updated.(dashboardModel)
	if len(result.chatLines) != 1 || result.client != currentSession || command != nil {
		t.Fatal("old session changed current conversation")
	}
}
