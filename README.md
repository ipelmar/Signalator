# Signalator

[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

Signalator is a terminal chat client for [Bettor](https://github.com/ipelmar/Bettor). Save a contact by their Bettor ID, share a private invite, and exchange live messages over two Relaytor circuits. Your local Bettor node builds the circuits, keeps the contact keys, and authenticates and encrypts the conversation.

## Features

- **Bettor contacts.** Save a stable Bettor contact ID under a local nickname.
- **Private invitations.** Share an invite file with a specific contact. Bettor publishes and fetches the encrypted meeting offer through its onion circuits.
- **Live terminal chat.** Open a two-way session with an authenticated contact. No chat history is stored by Signalator.

## Quick setup

On Linux or WSL, install Go 1.25.7 or newer and run an updated Bettor node with the Relaytor API enabled. You need access to reachable Relaytor-capable relays.

```sh
git clone https://github.com/ipelmar/Signalator.git
cd Signalator
go install ./cmd/signalator
export PATH="$(go env GOPATH)/bin:$PATH"
signalator status
```

Bob runs `signalator id` and gives Alice his ID. Alice saves his ID, creates a private invite file, and starts waiting.

```sh
signalator contact add bob "$BOB_ID"
signalator invite bob call.invite
signalator listen call.invite
```

Alice shares `call.invite` privately. Bob runs `signalator join call.invite`. Once connected, each person can type a message and press Enter. Type `/quit` to disconnect.

## Developer quick start

```sh
go test -race ./...
go build -o bin/signalator ./cmd/signalator
```

See the [technical guide](docs/README.md) for starting Bettor, configuring the socket, the API contract, tests, and privacy limits.

## License

MIT. See [LICENSE](LICENSE).
