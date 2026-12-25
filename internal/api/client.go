// Package api implements the version 1 Bettor Relaytor socket contract.
package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const Version = 1
const MaxMessage = 4096

type Request struct {
	Version int    `json:"version"`
	Action  string `json:"action"`
	Contact string `json:"contact,omitempty"`
	Invite  string `json:"invite,omitempty"`
	Text    string `json:"text,omitempty"`
}

type Event struct {
	Version int    `json:"version"`
	Type    string `json:"type"`
	Contact string `json:"contact"`
	Peer    string `json:"peer"`
	Invite  string `json:"invite"`
	Text    string `json:"text"`
	Ready   bool   `json:"ready"`
}

type Client struct {
	connection net.Conn
	encoder    *json.Encoder
	decoder    *bufio.Scanner
	stop       func() bool
}

func Dial(ctx context.Context, path string) (*Client, error) {
	dialer := net.Dialer{Timeout: 3 * time.Second}
	connection, err := dialer.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("can't reach Bettor's Relaytor API at %s: %w\nStart or restart the current Bettor node first; run `bettor` in another terminal. If Bettor uses a custom data directory, pass `-socket /path/to/bettor/control/relaytor.sock`", path, err)
	}
	scanner := bufio.NewScanner(connection)
	scanner.Buffer(make([]byte, 4096), 32<<10)
	return &Client{connection, json.NewEncoder(connection), scanner, context.AfterFunc(ctx, func() { connection.Close() })}, nil
}

func (client *Client) Close() error {
	client.stop()
	return client.connection.Close()
}

func (client *Client) Send(request Request) error {
	request.Version = Version
	client.connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return client.encoder.Encode(request)
}

func (client *Client) Read() (Event, error) {
	var event Event
	if !client.decoder.Scan() {
		if err := client.decoder.Err(); err != nil {
			return event, err
		}
		return event, io.EOF
	}
	if err := json.Unmarshal(client.decoder.Bytes(), &event); err != nil {
		return event, err
	}
	if event.Version != Version {
		return event, errors.New("incompatible Bettor Relaytor API version")
	}
	if event.Type == "error" {
		if event.Text == "unknown Relaytor API action" {
			return event, errors.New("this Bettor version does not support DHT inbox calls; update and restart Bettor")
		}
		return event, errors.New(event.Text)
	}
	return event, nil
}
