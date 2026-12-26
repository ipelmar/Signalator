package app

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ipelmar/Relaytor/src/relaytor"
	"github.com/ipelmar/Routor/src/internal/contacts"
	"github.com/ipelmar/Routor/src/internal/history"
)

type dashboardPage uint8

const (
	pageHome dashboardPage = iota
	pageContacts
	pageCalls
	pageWatch
	pageForm
	pageChat
)

type dashboardForm uint8

const (
	formNone dashboardForm = iota
	formContactName
	formContactID
	formInvitePath
	formListenPath
	formJoinPath
)

type dashboardModel struct {
	ctx             context.Context
	socket          string
	store           contacts.Store
	historyStore    history.Store
	page            dashboardPage
	form            dashboardForm
	input           textinput.Model
	formPrompt      string
	contactName     string
	contacts        []contacts.Contact
	selected        int
	menuSelected    int
	callSelected    int
	watchStatus     string
	watchBusy       bool
	watchInvite     string
	watchPeer       string
	ignoredInvite   string
	watchContext    context.Context
	cancelWatch     context.CancelFunc
	sessionCancel   context.CancelFunc
	width           int
	height          int
	contactID       string
	ready           bool
	statusKnown     bool
	statusBusy      bool
	notice          string
	client          *relaytor.Session
	chatScanner     *bufio.Scanner
	sessionProgress chan string
	chatPeer        string
	chatState       string
	chatLines       []string
}

type dashboardStatusMsg struct {
	status relaytor.Status
	err    error
}

type dashboardContactsMsg struct {
	contacts []contacts.Contact
	err      error
}

type dashboardSessionStartMsg struct {
	session *relaytor.Session
	err     error
}

type dashboardSessionEventMsg struct {
	session *relaytor.Session
	text    string
	err     error
}

type dashboardSessionProgressMsg struct {
	text string
	open bool
}

type dashboardNoticeMsg string

type dashboardIncomingMsg struct {
	call  relaytor.IncomingCall
	found bool
	err   error
}

type dashboardScanTickMsg struct{}
type dashboardSessionHealthMsg struct{ session *relaytor.Session }

func sessionHealthTick(session *relaytor.Session) tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return dashboardSessionHealthMsg{session} })
}

var (
	styleBrand    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#C9A7FF"))
	styleMuted    = lipgloss.NewStyle().Foreground(lipgloss.Color("#85839A"))
	styleBright   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F4F1FA"))
	styleGood     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#6DE3B0"))
	styleBad      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FF718A"))
	styleCard     = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#49445B")).Padding(1, 2)
	styleSelected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#E7D8FF")).Background(lipgloss.Color("#342849")).Padding(0, 1)
	styleKey      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#BFA1F7"))
)

var dashboardMenu = []string{
	"Overview",
	"Contacts",
	"Calls",
}

func runDashboard(ctx context.Context, socket, data string, input io.Reader, output, diagnostics io.Writer) error {
	textField := textinput.New()
	textField.Prompt = "  › "
	textField.CharLimit = 1024
	model := dashboardModel{
		ctx:          ctx,
		socket:       socket,
		store:        contacts.Store{Directory: filepath.Join(data, "contacts")},
		historyStore: history.NewStore(filepath.Join(data, "history")),
		page:         pageHome,
		input:        textField,
		chatState:    "Not connected",
	}
	program := tea.NewProgram(model, tea.WithContext(ctx), tea.WithAltScreen(), tea.WithInput(input), tea.WithOutput(output))
	finalModel, err := program.Run()
	if final, ok := finalModel.(dashboardModel); ok {
		final.stopWatching()
		final.closeChat()
	}
	if err != nil {
		fmt.Fprintln(diagnostics, "Routor UI stopped:", err)
	}
	return err
}

func (model dashboardModel) Init() tea.Cmd {
	return tea.Batch(model.refreshStatus(), model.loadContacts())
}

func (model dashboardModel) refreshStatus() tea.Cmd {
	return func() tea.Msg {
		status, err := relaytor.NewClient(model.socket).Status(model.ctx)
		return dashboardStatusMsg{status: status, err: err}
	}
}

func (model dashboardModel) loadContacts() tea.Cmd {
	return func() tea.Msg {
		entries, err := model.store.List()
		return dashboardContactsMsg{contacts: entries, err: err}
	}
}

func (model dashboardModel) startSession(ctx context.Context, action, value string, progress chan<- string) tea.Cmd {
	return func() tea.Msg {
		defer close(progress)
		client := relaytor.NewClient(model.socket)
		options := relaytor.SessionOptions{OnProgress: func(text string) {
			select {
			case progress <- text:
			case <-ctx.Done():
			}
		}}
		var session *relaytor.Session
		var err error
		switch action {
		case "ring":
			var contactID relaytor.ContactID
			contactID, err = relaytor.ParseContactID(value)
			if err == nil {
				session, err = client.Call(ctx, contactID, options)
			}
		case "listen", "join":
			var invite relaytor.Invite
			invite, err = relaytor.ParseInvite(value)
			if err == nil && action == "listen" {
				session, err = client.Listen(ctx, invite, options)
			} else if err == nil {
				session, err = client.Accept(ctx, invite, options)
			}
		default:
			err = fmt.Errorf("unknown Relaytor session action %q", action)
		}
		return dashboardSessionStartMsg{session: session, err: err}
	}
}

func waitForSessionProgress(progress <-chan string) tea.Cmd {
	return func() tea.Msg {
		text, open := <-progress
		return dashboardSessionProgressMsg{text: text, open: open}
	}
}

func (model dashboardModel) beginSession(action, value string) (dashboardModel, tea.Cmd) {
	sessionContext, cancel := context.WithCancel(model.ctx)
	model.sessionCancel = cancel
	model.page = pageChat
	model.chatState = "Building Relaytor circuit"
	model.chatPeer = ""
	model.chatLines = nil
	model.sessionProgress = make(chan string, 8)
	return model, tea.Batch(
		model.startSession(sessionContext, action, value, model.sessionProgress),
		waitForSessionProgress(model.sessionProgress),
	)
}

func (model dashboardModel) readSession() tea.Cmd {
	scanner := model.chatScanner
	session := model.client
	return func() tea.Msg {
		if scanner == nil {
			return dashboardSessionEventMsg{session: session, err: io.EOF}
		}
		if scanner.Scan() {
			return dashboardSessionEventMsg{session: session, text: scanner.Text()}
		}
		err := scanner.Err()
		if err == nil {
			err = io.EOF
		}
		return dashboardSessionEventMsg{session: session, err: err}
	}
}

func (model dashboardModel) scanIncomingCall() tea.Cmd {
	ctx, socket := model.watchContext, model.socket
	if ctx == nil {
		ctx = model.ctx
	}
	return func() tea.Msg {
		call, found, err := relaytor.NewClient(socket).Incoming(ctx)
		return dashboardIncomingMsg{call: call, found: found, err: err}
	}
}

func (model dashboardModel) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		model.width, model.height = message.Width, message.Height
		return model, nil
	case dashboardStatusMsg:
		model.statusBusy = false
		model.statusKnown = message.err == nil && contacts.ValidID(string(message.status.ContactID))
		if model.statusKnown {
			model.contactID = string(message.status.ContactID)
			model.ready = message.status.Ready
			model.notice = ""
		} else if message.err != nil {
			model.notice = message.err.Error()
		} else {
			model.notice = "Bettor returned an invalid contact ID."
		}
		return model, nil
	case dashboardContactsMsg:
		if message.err != nil {
			model.notice = message.err.Error()
		} else {
			model.contacts = message.contacts
		}
		return model, nil
	case dashboardSessionStartMsg:
		if model.page != pageChat {
			if message.session != nil {
				message.session.Close()
			}
			return model, nil
		}
		if message.err != nil {
			if model.sessionCancel != nil {
				model.sessionCancel()
				model.sessionCancel = nil
			}
			model.notice = message.err.Error()
			model.page = pageHome
			return model, nil
		}
		model.client = message.session
		model.chatPeer = string(message.session.PeerID)
		model.chatState = "Secure circuit connected"
		model.chatLines = nil
		previous, historyError := model.historyStore.List(model.chatPeer)
		if historyError != nil {
			model.notice = "Couldn't load conversation history: " + historyError.Error()
		} else {
			for _, entry := range previous {
				prefix := "THEM  "
				if entry.Direction == "you" {
					prefix = "YOU   "
				}
				model.chatLines = appendBounded(model.chatLines, prefix+terminalText(entry.Text))
			}
		}
		model.input.Reset()
		focusCommand := model.input.Focus()
		model.chatScanner = bufio.NewScanner(message.session)
		model.chatScanner.Buffer(make([]byte, 4096), 64<<10)
		model.page = pageChat
		return model, tea.Batch(focusCommand, model.readSession(), sessionHealthTick(model.client))
	case dashboardSessionHealthMsg:
		if message.session != model.client || model.client == nil {
			return model, nil
		}
		status := model.client.PathStatus()
		if status.Incoming == 0 || status.Outgoing == 0 {
			model.chatState = "Recovering connection…"
		} else if status.Incoming < 3 || status.Outgoing < 3 {
			model.chatState = "Connected · restoring standby routes"
		} else {
			model.chatState = "Secure session · two standby paths ready"
		}
		return model, sessionHealthTick(model.client)
	case dashboardSessionEventMsg:
		if model.page != pageChat || model.client == nil || message.session != model.client {
			return model, nil
		}
		if message.err != nil {
			if model.ctx.Err() != nil {
				return model, tea.Quit
			}
			model.chatState = "Disconnected"
			model.notice = "Chat ended: " + message.err.Error()
			model.closeChat()
			model.page = pageHome
			return model, nil
		}
		text := terminalText(message.text)
		if err := model.historyStore.Append(model.chatPeer, "them", text); err != nil {
			model.notice = "Couldn't save conversation message: " + err.Error()
		}
		model.chatLines = appendBounded(model.chatLines, "THEM  "+text)
		return model, model.readSession()
	case dashboardSessionProgressMsg:
		if model.page == pageChat && message.open {
			model.chatState = terminalText(message.text)
			return model, waitForSessionProgress(model.sessionProgress)
		}
		return model, nil
	case dashboardNoticeMsg:
		model.notice = string(message)
		return model, nil
	case dashboardIncomingMsg:
		model.watchBusy = false
		if model.page != pageWatch {
			return model, nil
		}
		if message.err != nil {
			model.watchStatus = "DHT scan failed: " + message.err.Error()
			return model, tea.Tick(5*time.Second, func(time.Time) tea.Msg { return dashboardScanTickMsg{} })
		}
		if message.found {
			if !contacts.ValidID(string(message.call.Caller)) {
				model.watchStatus = "Bettor returned an invalid incoming call."
				return model, tea.Tick(5*time.Second, func(time.Time) tea.Msg { return dashboardScanTickMsg{} })
			}
			if string(message.call.Invite) != model.ignoredInvite {
				model.watchInvite = string(message.call.Invite)
				model.watchPeer = string(message.call.Caller)
				model.watchStatus = "Incoming call found"
				return model, nil
			}
		} else {
			model.watchStatus = "No incoming calls yet. Checking the DHT again shortly…"
		}
		return model, tea.Tick(8*time.Second, func(time.Time) tea.Msg { return dashboardScanTickMsg{} })
	case dashboardScanTickMsg:
		if model.page == pageWatch && !model.watchBusy && model.watchInvite == "" {
			model.watchBusy = true
			return model, model.scanIncomingCall()
		}
		return model, nil
	case tea.KeyMsg:
		if model.page == pageChat {
			return model.updateChat(message)
		}
		if model.page == pageForm {
			return model.updateForm(message)
		}
		if model.page == pageWatch {
			return model.updateWatch(message)
		}
		return model.updateNavigation(message)
	}
	return model, nil
}

func (model dashboardModel) updateNavigation(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "ctrl+c", "q":
		model.closeChat()
		return model, tea.Quit
	case "up", "k":
		if model.page == pageContacts && len(model.contacts) > 0 {
			model.selected = (model.selected + len(model.contacts) - 1) % len(model.contacts)
		} else if model.page == pageCalls {
			model.callSelected = (model.callSelected + 1) % 2
		} else {
			model.menuSelected = (model.menuSelected + len(dashboardMenu) - 1) % len(dashboardMenu)
		}
	case "down", "j":
		if model.page == pageContacts && len(model.contacts) > 0 {
			model.selected = (model.selected + 1) % len(model.contacts)
		} else if model.page == pageCalls {
			model.callSelected = (model.callSelected + 1) % 2
		} else {
			model.menuSelected = (model.menuSelected + 1) % len(dashboardMenu)
		}
	case "esc", "left":
		model.page = pageHome
	case "r":
		if model.page == pageContacts && len(model.contacts) > 0 {
			return model.beginSession("ring", model.contacts[model.selected].ID)
		}
		model.statusBusy = true
		return model, model.refreshStatus()
	case "a":
		if model.page == pageContacts {
			model.contactName = ""
			model = model.beginForm(formContactName, "Choose a nickname for this contact", "")
		}
	case "c":
		if model.page == pageContacts && len(model.contacts) > 0 {
			model = model.beginForm(formInvitePath, "Save this private invite as", "call.invite")
		}
	case "enter", "right":
		if model.page == pageContacts {
			if len(model.contacts) > 0 {
				model = model.beginForm(formInvitePath, "Where should the private invite be saved?", "call.invite")
			} else {
				model.notice = "Add a contact first with A."
			}
		} else if model.page == pageCalls {
			if model.callSelected == 0 {
				model.page = pageWatch
				model.watchStatus = "Starting encrypted inbox scan through Bettor…"
				model.watchBusy = true
				model.watchInvite = ""
				model.watchPeer = ""
				model.ignoredInvite = ""
				model.watchContext, model.cancelWatch = context.WithCancel(model.ctx)
				return model, model.scanIncomingCall()
			} else {
				model = model.beginForm(formJoinPath, "Path to the invite file you received", "call.invite")
			}
		} else {
			return model.activateMenu()
		}
	case "1", "2", "3":
		model.menuSelected = int(key.String()[0] - '1')
		return model.activateMenu()
	}
	return model, nil
}

func (model dashboardModel) activateMenu() (tea.Model, tea.Cmd) {
	switch model.menuSelected {
	case 0:
		model.page = pageHome
		model.statusBusy = true
		return model, model.refreshStatus()
	case 1:
		model.page = pageContacts
		return model, model.loadContacts()
	case 2:
		model.page = pageCalls
	}
	return model, nil
}

func (model dashboardModel) beginForm(kind dashboardForm, prompt, value string) dashboardModel {
	model.page = pageForm
	model.form = kind
	model.formPrompt = prompt
	model.input.SetValue(value)
	model.input.Placeholder = value
	model.input.Prompt = "  › "
	model.input.Focus()
	model.notice = ""
	return model
}

func (model dashboardModel) updateForm(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.String() == "esc" {
		model.page = pageHome
		model.form = formNone
		model.input.Blur()
		return model, nil
	}
	if key.String() != "enter" {
		var command tea.Cmd
		model.input, command = model.input.Update(key)
		return model, command
	}
	value := strings.TrimSpace(model.input.Value())
	switch model.form {
	case formContactName:
		if value == "" {
			model.notice = "Enter a nickname first."
			return model, nil
		}
		model.contactName = value
		model = model.beginForm(formContactID, "Paste the contact's Relaytor ID", "")
		return model, nil
	case formContactID:
		if err := model.store.Add(contacts.Contact{Name: model.contactName, ID: value}); err != nil {
			model.notice = err.Error()
			return model, nil
		}
		model.notice = "Saved contact “" + model.contactName + "”."
		model.page = pageContacts
		model.form = formNone
		return model, model.loadContacts()
	case formInvitePath:
		if len(model.contacts) == 0 || model.selected >= len(model.contacts) {
			model.notice = "Select a contact first."
			model.page = pageContacts
			return model, model.loadContacts()
		}
		contact := model.contacts[model.selected]
		model.page = pageHome
		model.form = formNone
		return model, model.createInvite(contact.ID, value)
	case formListenPath, formJoinPath:
		invite, err := readInvite(value)
		if err != nil {
			model.notice = "Couldn't open that invite: " + err.Error()
			return model, nil
		}
		action := "listen"
		if model.form == formJoinPath {
			action = "join"
		}
		model.form = formNone
		model.notice = ""
		model.input.SetValue("")
		return model.beginSession(action, invite)
	}
	return model, nil
}

func (model dashboardModel) updateWatch(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "ctrl+c", "q":
		model.stopWatching()
		return model, tea.Quit
	case "esc", "left":
		model.stopWatching()
		model.page = pageCalls
		model.watchBusy = false
		return model, nil
	case "enter":
		if model.watchInvite != "" {
			invite := model.watchInvite
			model.stopWatching()
			model.watchInvite = ""
			model.watchBusy = false
			return model.beginSession("join", invite)
		}
	case "d", "n":
		if model.watchInvite != "" {
			model.ignoredInvite = model.watchInvite
			model.watchInvite = ""
			model.watchPeer = ""
			model.watchStatus = "Call dismissed. Continuing to scan the DHT…"
			model.watchBusy = true
			return model, model.scanIncomingCall()
		}
	case "r":
		if !model.watchBusy {
			model.watchBusy = true
			return model, model.scanIncomingCall()
		}
	}
	return model, nil
}

func (model dashboardModel) createInvite(contactID, path string) tea.Cmd {
	ctx, socket := model.ctx, model.socket
	return func() tea.Msg {
		parsedID, err := relaytor.ParseContactID(contactID)
		if err != nil {
			return dashboardNoticeMsg(err.Error())
		}
		invite, err := relaytor.NewClient(socket).CreateInvite(ctx, parsedID)
		if err != nil {
			return dashboardNoticeMsg(err.Error())
		}
		if err := writePrivateFile(path, string(invite)); err != nil {
			return dashboardNoticeMsg("Couldn't save invite: " + err.Error())
		}
		return dashboardNoticeMsg("Private invite saved to " + path + ". Share it privately.")
	}
}

func (model dashboardModel) updateChat(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "ctrl+c", "esc":
		model.closeChat()
		model.page = pageHome
		model.notice = "Chat closed."
		return model, nil
	case "enter":
		message := strings.TrimSpace(model.input.Value())
		model.input.SetValue("")
		if message == "/quit" {
			model.closeChat()
			model.page = pageHome
			model.notice = "Chat closed."
			return model, nil
		}
		if message == "" || model.client == nil {
			return model, nil
		}
		if len(message) > 4096 || terminalText(message) != message {
			model.notice = "Message must be plain text up to 4096 bytes."
			return model, nil
		}
		if _, err := model.client.Write([]byte(message + "\n")); err != nil {
			model.notice = "Message send failed: " + err.Error()
			return model, nil
		}
		if err := model.historyStore.Append(model.chatPeer, "you", message); err != nil {
			model.notice = "Couldn't save conversation message: " + err.Error()
		}
		model.chatLines = appendBounded(model.chatLines, "YOU   "+message)
		return model, nil
	}
	var command tea.Cmd
	model.input, command = model.input.Update(key)
	return model, command
}

func appendBounded(lines []string, line string) []string {
	lines = append(lines, line)
	if len(lines) > 200 {
		lines = append([]string(nil), lines[len(lines)-200:]...)
	}
	return lines
}

func (model *dashboardModel) closeChat() {
	if model.client != nil {
		_ = model.client.Close()
		model.client = nil
	}
	if model.sessionCancel != nil {
		model.sessionCancel()
		model.sessionCancel = nil
	}

	model.chatScanner = nil
	model.input.Blur()
}

func (model *dashboardModel) stopWatching() {
	if model.cancelWatch != nil {
		model.cancelWatch()
		model.cancelWatch = nil
		model.watchContext = nil
	}
}

func (model dashboardModel) View() string {
	width := model.width
	if width < 68 {
		width = 68
	}
	contentWidth := width - 8
	if contentWidth > 118 {
		contentWidth = 118
	}
	brand := styleBrand.Render(" S I G N A L A T O R ")
	header := lipgloss.JoinHorizontal(lipgloss.Center, brand, styleMuted.Render("  /  private conversations over Relaytor over Bettor"))
	statusText := styleBad.Render("● OFFLINE")
	if model.statusKnown {
		statusText = styleGood.Render("● BETTOR ONLINE")
	}
	readiness := styleBad.Render("Waiting for a relay identity")
	if model.ready {
		readiness = styleGood.Render("Relaytor is ready")
	}
	if model.statusBusy {
		readiness = styleMuted.Render("Checking node…")
	}
	id := "not available"
	if model.statusKnown {
		id = model.contactID
	}
	statusCard := styleCard.Width(contentWidth).Render(lipgloss.JoinVertical(lipgloss.Left,
		lipgloss.JoinHorizontal(lipgloss.Top, statusText, styleMuted.Render("     "), readiness),
		styleMuted.Render("YOUR CONTACT ID"),
		styleBright.Render(id),
	))
	var body string
	switch model.page {
	case pageContacts:
		body = model.viewContacts(contentWidth)
	case pageCalls:
		body = model.viewCalls(contentWidth)
	case pageWatch:
		body = model.viewWatch(contentWidth)
	case pageForm:
		body = model.viewForm(contentWidth)
	case pageChat:
		body = model.viewChat(contentWidth)
	default:
		body = model.viewHome(contentWidth)
	}
	footer := styleMuted.Render("↑/↓ navigate   Enter select   R refresh   Esc back   Q quit")
	if model.page == pageContacts {
		footer = styleMuted.Render("A add contact   C create invite   R call selected contact   Esc back")
	} else if model.page == pageCalls {
		footer = styleMuted.Render("↑/↓ choose   Enter continue   Esc back")
	} else if model.page == pageWatch {
		footer = styleMuted.Render("Enter accept call   D dismiss   R scan now   Esc stop scanning")
	} else if model.page == pageForm {
		footer = styleMuted.Render("Enter confirm   Esc cancel")
	} else if model.page == pageChat {
		footer = styleMuted.Render("Enter send   /quit leave chat   Esc close")
	}
	parts := []string{header, statusCard, body}
	if model.notice != "" {
		color := styleMuted
		if strings.Contains(strings.ToLower(model.notice), "couldn't") || strings.Contains(strings.ToLower(model.notice), "failed") || strings.Contains(strings.ToLower(model.notice), "invalid") || strings.Contains(strings.ToLower(model.notice), "can't") {
			color = styleBad
		}
		parts = append(parts, color.Width(contentWidth).Render(model.notice))
	}
	parts = append(parts, footer)
	return lipgloss.NewStyle().Width(contentWidth).Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}

func (model dashboardModel) viewHome(width int) string {
	var options []string
	for index, item := range dashboardMenu {
		line := fmt.Sprintf("%s  %s", styleKey.Render(fmt.Sprintf("%d", index+1)), item)
		if index == model.menuSelected {
			line = styleSelected.Width(27).Render("› " + item)
		}
		options = append(options, line)
	}
	left := styleCard.Width(31).Render(styleBright.Render("GO TO") + "\n\n" + strings.Join(options, "\n"))
	message := "Your conversations stay tied to contact IDs. Bettor builds the encrypted Relaytor path; Routor gives you the controls."
	if !model.ready {
		message += "\n\n" + styleMuted.Render("Turn on mining and visibility in Bettor, then wait for a ticket and verified peers.")
	}
	right := styleCard.Width(max(28, width-39)).Render(styleBright.Render("PRIVATE BY DESIGN") + "\n\n" + message + "\n\n" + styleMuted.Render("Create a private invite, share it with your contact, then connect."))
	return lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right)
}

func (model dashboardModel) viewContacts(width int) string {
	var lines []string
	if len(model.contacts) == 0 {
		lines = append(lines, styleMuted.Render("No contacts saved yet. Choose Add a contact to get started."))
	} else {
		for index, contact := range model.contacts {
			id := contact.ID
			if len(id) > 54 {
				id = id[:22] + "…" + id[len(id)-18:]
			}
			line := fmt.Sprintf("%-22s %s", contact.Name, styleMuted.Render(id))
			if index == model.selected {
				line = styleSelected.Width(max(20, width-8)).Render("› " + line)
			}
			lines = append(lines, line)
		}
	}
	return styleCard.Width(width).Render(styleBrand.Render("CONTACTS") + "\n\n" + strings.Join(lines, "\n") + "\n\n" + styleMuted.Render("A  add contact     C  create invite     R  call selected contact"))
}

func (model dashboardModel) viewCalls(width int) string {
	options := []string{
		"Scan for incoming calls",
		"Join a call",
	}
	var lines []string
	for index, option := range options {
		line := "  " + option
		if index == model.callSelected {
			line = styleSelected.Width(32).Render("› " + option)
		}
		lines = append(lines, line)
	}
	content := styleBrand.Render("CALLS") + "\n\n" + strings.Join(lines, "\n\n") + "\n\n" +
		styleMuted.Render("Incoming calls are checked through Bettor's encrypted DHT inbox. You can also join with a shared invite file.")
	return styleCard.Width(width).Render(content)
}

func (model dashboardModel) viewWatch(width int) string {
	content := styleBrand.Render("INCOMING CALLS") + "\n\n" + styleMuted.Render(model.watchStatus)
	if model.watchBusy {
		content += "\n\n" + styleGood.Render("◌  Scanning Bettor DHT through a Relaytor circuit")
	}
	if model.watchInvite != "" {
		peer := model.watchPeer
		if len(peer) > 46 {
			peer = peer[:20] + "…" + peer[len(peer)-18:]
		}
		content = styleBrand.Render("INCOMING CALL") + "\n\n" + styleBright.Render("Caller  "+peer) + "\n\n" +
			styleGood.Render("Press Enter to accept") + "\n" + styleMuted.Render("Press D to dismiss this call and keep scanning.")
	}
	return styleCard.Width(width).Render(content)
}

func (model dashboardModel) viewForm(width int) string {
	title := ""
	help := ""
	switch model.form {
	case formContactName:
		title, help = "ADD A CONTACT", "Pick a short name you'll recognize."
	case formContactID:
		title, help = "CONTACT ID", "Paste the Relaytor ID your contact shared with you."
	case formInvitePath:
		title, help = "CREATE PRIVATE INVITE", "This file contains a secret. Share it only with the selected contact."
	case formListenPath:
		title, help = "WAIT FOR YOUR CONTACT", "Open the invite file the other person sent you."
	case formJoinPath:
		title, help = "JOIN A CONVERSATION", "Open the invite file the other person sent you."
	}
	return styleCard.Width(width).Render(styleBrand.Render(title) + "\n\n" + styleMuted.Render(model.formPrompt+"\n"+help) + "\n\n" + model.input.View())
}

func (model dashboardModel) viewChat(width int) string {
	peer := model.chatPeer
	if peer == "" {
		peer = "waiting for contact"
	} else if len(peer) > 42 {
		peer = peer[:18] + "…" + peer[len(peer)-16:]
	}
	state := styleMuted.Render(model.chatState)
	if model.chatPeer != "" {
		state = styleGood.Render(model.chatState)
	}
	lines := append([]string(nil), model.chatLines...)
	if len(lines) > 12 {
		lines = lines[len(lines)-12:]
	}
	if len(lines) == 0 {
		lines = append(lines, styleMuted.Render("No messages yet. Say hello when your contact joins."))
	}
	for index, line := range lines {
		if strings.HasPrefix(line, "YOU   ") {
			lines[index] = styleBrand.Render("YOU") + "   " + strings.TrimPrefix(line, "YOU   ")
		} else if strings.HasPrefix(line, "THEM  ") {
			lines[index] = styleGood.Render("THEM") + "  " + strings.TrimPrefix(line, "THEM  ")
		}
	}
	return styleCard.Width(width).Render(styleBrand.Render("LIVE CONVERSATION") + "   " + styleMuted.Render(peer) + "\n" + state + "\n\n" + strings.Join(lines, "\n") + "\n\n" + model.input.View())
}
