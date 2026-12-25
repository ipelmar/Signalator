// Package app implements the Signalator terminal interface.
package app

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ipelmar/Signalator/internal/api"
	"github.com/ipelmar/Signalator/internal/contacts"
)

const usage = `Usage: signalator [-socket PATH] [-data DIR] COMMAND

  status                      Show Bettor readiness
  id                          Print your Bettor contact ID
  contact add NAME ID          Save a contact locally
  contacts                    List saved contacts
  invite CONTACT FILE          Create a private invite file
  ring CONTACT                 Call a contact through their Bettor inbox
  incoming                     Check for a call in your Bettor inbox
  listen FILE                 Publish an offer and wait for the contact
  join FILE                   Find the offer and connect

Use /quit to close a connected chat.
`

func defaultPaths() (socket, data string) {
	root := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(root) {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, ".local", "share")
	}
	bettorData := os.Getenv("BETTOR_DATA")
	if bettorData == "" {
		bettorData = filepath.Join(root, "bettor")
	}
	return filepath.Join(bettorData, "control", "relaytor.sock"), filepath.Join(root, "signalator")
}

func Run(ctx context.Context, args []string, input io.Reader, output, diagnostics io.Writer) error {
	socket, data := defaultPaths()
	flags := flag.NewFlagSet("signalator", flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	socketPath := flags.String("socket", socket, "Bettor Relaytor Unix socket")
	dataDirectory := flags.String("data", data, "Signalator data directory")
	flags.Usage = func() { fmt.Fprint(diagnostics, usage) }
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	args = flags.Args()
	if len(args) == 0 && terminalAttached(input, output) {
		return runDashboard(ctx, *socketPath, *dataDirectory, input, output, diagnostics)
	}
	if len(args) == 0 || args[0] == "help" {
		fmt.Fprint(output, usage)
		return nil
	}
	store := contacts.Store{Directory: filepath.Join(*dataDirectory, "contacts")}
	switch args[0] {
	case "contact":
		if len(args) != 4 || args[1] != "add" {
			return errors.New("use: signalator contact add NAME ID")
		}
		if err := store.Add(contacts.Contact{Name: args[2], ID: args[3]}); err != nil {
			return err
		}
		fmt.Fprintf(output, "Saved %s\n", args[2])
		return nil
	case "contacts":
		if len(args) != 1 {
			return errors.New("use: signalator contacts")
		}
		entries, err := store.List()
		if err != nil {
			return err
		}
		for _, contact := range entries {
			fmt.Fprintf(output, "%s\t%s\n", contact.Name, contact.ID)
		}
		return nil
	case "status", "id":
		if len(args) != 1 {
			return fmt.Errorf("use: signalator %s", args[0])
		}
		event, err := exchange(ctx, *socketPath, api.Request{Action: "status"}, "status")
		if err != nil {
			return err
		}
		if !contacts.ValidID(event.Contact) {
			return errors.New("Bettor returned an invalid contact ID")
		}
		if args[0] == "id" {
			fmt.Fprintln(output, event.Contact)
			return nil
		}
		fmt.Fprintf(output, "Contact ID: %s\nRelaytor ready: %t\n", event.Contact, event.Ready)
		return nil
	case "invite":
		if len(args) != 3 {
			return errors.New("use: signalator invite CONTACT FILE")
		}
		contact, err := store.Resolve(args[1])
		if err != nil {
			return err
		}
		event, err := exchange(ctx, *socketPath, api.Request{Action: "invite", Contact: contact}, "invite")
		if err != nil {
			return err
		}
		if !validInvite(event.Invite) {
			return errors.New("Bettor returned an invalid invite")
		}
		if err := writePrivateFile(args[2], event.Invite); err != nil {
			return err
		}
		fmt.Fprintf(output, "Invite saved to %s\n", args[2])
		return nil
	case "ring":
		if len(args) != 2 {
			return errors.New("use: signalator ring CONTACT")
		}
		contact, err := store.Resolve(args[1])
		if err != nil {
			return err
		}
		return chat(ctx, *socketPath, api.Request{Action: "ring", Contact: contact}, input, output, diagnostics)
	case "incoming":
		if len(args) != 1 {
			return errors.New("use: signalator incoming")
		}
		lookupContext, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		client, err := api.Dial(lookupContext, *socketPath)
		if err != nil {
			return err
		}
		defer client.Close()
		if err := client.Send(api.Request{Action: "incoming"}); err != nil {
			return err
		}
		event, err := client.Read()
		if err == nil && event.Type == "incoming" {
			fmt.Fprintf(output, "Incoming call from %s\nInvite: %s\n", event.Peer, event.Invite)
			return nil
		}
		if err != nil {
			return err
		}
		if event.Type == "waiting" {
			fmt.Fprintln(output, "No incoming calls.")
			return nil
		}
		return errors.New("unexpected Bettor inbox response")
	case "listen", "join":
		if len(args) != 2 {
			return fmt.Errorf("use: signalator %s FILE", args[0])
		}
		invite, err := readInvite(args[1])
		if err != nil {
			return err
		}
		return chat(ctx, *socketPath, api.Request{Action: args[0], Invite: invite}, input, output, diagnostics)
	default:
		return fmt.Errorf("unknown command %q (run signalator help)", args[0])
	}
}

func terminalAttached(input io.Reader, output io.Writer) bool {
	inFile, inputIsFile := input.(*os.File)
	outFile, outputIsFile := output.(*os.File)
	if !inputIsFile || !outputIsFile {
		return false
	}
	inInfo, inErr := inFile.Stat()
	outInfo, outErr := outFile.Stat()
	return inErr == nil && outErr == nil && inInfo.Mode()&os.ModeCharDevice != 0 && outInfo.Mode()&os.ModeCharDevice != 0
}

func exchange(parent context.Context, socket string, request api.Request, expected string) (api.Event, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	client, err := api.Dial(ctx, socket)
	if err != nil {
		return api.Event{}, err
	}
	defer client.Close()
	if err := client.Send(request); err != nil {
		return api.Event{}, err
	}
	event, err := client.Read()
	if err == nil && event.Type != expected {
		return event, errors.New("unexpected Bettor API response")
	}
	return event, err
}

func validInvite(invite string) bool {
	if len(invite) != len("relaytor1-")+128 || !strings.HasPrefix(invite, "relaytor1-") {
		return false
	}
	for _, char := range strings.TrimPrefix(invite, "relaytor1-") {
		if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_') {
			return false
		}
	}
	return true
}

func readInvite(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 1025))
	if err != nil {
		return "", err
	}
	invite := strings.TrimSpace(string(raw))
	if len(raw) > 1024 || !validInvite(invite) {
		return "", errors.New("invalid Relaytor invite file")
	}
	return invite, nil
}

func writePrivateFile(path, invite string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := fmt.Fprintln(file, invite)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		return errors.Join(writeErr, closeErr)
	}
	return nil
}

// terminalText filters control sequences and directional overrides in text
// received from the contact or a node status event.
func terminalText(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsControl(char) && char != '\t' || unicode.Is(unicode.Cf, char) {
			return -1
		}
		return char
	}, text)
}

func chat(parent context.Context, socket string, request api.Request, input io.Reader, output, diagnostics io.Writer) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	client, err := api.Dial(ctx, socket)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.Send(request); err != nil {
		return err
	}
	for {
		event, err := client.Read()
		if err != nil {
			if parent.Err() != nil {
				return nil
			}
			return err
		}
		switch event.Type {
		case "waiting":
			fmt.Fprintln(diagnostics, terminalText(event.Text))
		case "connected":
			if !contacts.ValidID(event.Peer) {
				return errors.New("Bettor returned an invalid peer ID")
			}
			fmt.Fprintf(diagnostics, "Connected to %s. Type a message or /quit.\n", event.Peer)
			return exchangeMessages(ctx, cancel, client, input, output, diagnostics)
		default:
			return errors.New("unexpected Bettor session event")
		}
	}
}

func exchangeMessages(ctx context.Context, cancel context.CancelFunc, client *api.Client, input io.Reader, output, diagnostics io.Writer) error {
	inputError := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(input)
		scanner.Buffer(make([]byte, 4096), 64<<10)
		for scanner.Scan() {
			if ctx.Err() != nil {
				return
			}
			message := scanner.Text()
			if message == "/quit" {
				cancel()
				return
			}
			if message == "" {
				continue
			}
			if len(message) > api.MaxMessage || !utf8.ValidString(message) || terminalText(message) != message {
				fmt.Fprintln(diagnostics, "Message must be valid text of at most 4096 bytes.")
				continue
			}
			if err := client.Send(api.Request{Action: "send", Text: message}); err != nil {
				inputError <- err
				cancel()
				return
			}
		}
		if ctx.Err() != nil {
			return
		}
		if err := scanner.Err(); err != nil {
			inputError <- err
			cancel()
			return
		}
		if err := client.Send(api.Request{Action: "eof"}); err != nil {
			inputError <- err
			cancel()
		}
	}()
	for {
		event, err := client.Read()
		if err != nil {
			select {
			case err := <-inputError:
				return err
			default:
			}
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		switch event.Type {
		case "message":
			fmt.Fprintf(output, "peer> %s\n", terminalText(event.Text))
		case "closed":
			fmt.Fprintln(diagnostics, "Contact disconnected.")
			return nil
		default:
			return errors.New("unexpected Bettor chat event")
		}
	}
}
