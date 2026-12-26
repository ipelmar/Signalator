package app

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestCleanDisconnectProducesEOF(t *testing.T) {
	model := dashboardModel{chatScanner: bufio.NewScanner(strings.NewReader(""))}
	event := model.readSession()().(dashboardSessionEventMsg)
	if !errors.Is(event.err, io.EOF) {
		t.Fatalf("clean disconnect produced %v", event)
	}
}
