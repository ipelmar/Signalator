# Signalator

[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

Signalator is a terminal chat client built on the [Relaytor Go library](https://github.com/ipelmar/Relaytor), which uses a local [Bettor](https://github.com/ipelmar/Bettor) node for its network paths. Save a contact by Relaytor ID, share a private invite, and exchange live messages over encrypted circuits. Relaytor maintains standby paths and recovers the session after route failures.

## Features

- **Relaytor contacts.** Save a stable contact ID under a local nickname.
- **Private invitations.** Share an invite file with a specific contact. Bettor publishes and fetches the encrypted meeting offer through its onion circuits.
- **Live terminal chat.** Open a two-way session with an authenticated contact. No chat history is stored by Signalator.

## Quick setup

On Linux or WSL, install Go 1.25.7 or newer. Run a current Bettor node locally; Signalator's Relaytor library uses its local socket. You also need access to reachable Relaytor-capable relays.

```sh
# Terminal 1: install and start Bettor with its local Relaytor stream API.
cd ~/bettor
git pull
bettor -stop
./scripts/install.sh
bettor
# In the dashboard, turn on mining (M) and visibility (V), then press Q.
```

In Terminal 2, install and run Signalator:

```sh
git clone https://github.com/ipelmar/Signalator.git
cd Signalator
./scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
export PATH="$(go env GOPATH)/bin:$PATH"
signalator
```

The full-screen interface is organized into **Overview**, **Contacts**, and **Calls**. Add people and create invites under Contacts; wait for a call or join one under Calls. Use the arrow keys and Enter, or the number keys on the home screen. Press **Q** to quit. The Bettor node keeps running in the background.

Both people run `signalator id` and exchange the full contact IDs over a trusted channel. A contact ID is different from a libp2p peer ID. Save the other person's contact ID under Contacts. The caller selects that contact and presses **R**; the receiver opens Calls → Scan for incoming calls and presses Enter to accept.

To try Signalator with five local Docker nodes, including separate Alice and Bob Bettor endpoints, follow the [local demo](examples/local-demo/README.md). Start and stop it with `./examples/local-demo/demo.sh up` and `./examples/local-demo/demo.sh down`.

For scripts or terminals without a full-screen interface, the command line remains available:

```sh
signalator status
signalator id
signalator contact add bob "$BOB_ID"
signalator ring bob
signalator incoming
```

`signalator incoming` checks once and prints a private invite for manual joining. For the interactive accept flow, use the Calls screen. Once connected, each person can type a message and press Enter. Type `/quit` to disconnect.

Signalator depends on the Relaytor Go module for contact validation, call setup, and raw byte-stream sessions. It does not import Bettor's internal Go packages.

## Developer quick start

```sh
go test -race ./...
./scripts/build.sh
```

See the [technical guide](docs/README.md) for starting Bettor, configuring the socket, the API contract, tests, and privacy limits.

## License

MIT. See [LICENSE](LICENSE).
