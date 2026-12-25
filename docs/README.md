# Signalator technical guide

Signalator is a separate Go application. It connects to an already running local Bettor node via Unix socket. It has no dependency on Bettor's Go packages. Bettor owns the Relaytor key, mining, discovery, circuit setup, and end-to-end authenticated TLS. The two local apps exchange plaintext on the private Unix socket.

## Start Bettor

For a local five-node Docker walkthrough with two Signalator endpoints and three relay candidates, use the [local Relaytor demo](../examples/local-demo/README.md).

Install the current [Bettor release from source](https://github.com/ipelmar/Bettor#quick-install) on both machines. Use a network with Relaytor-capable relays and a reachable bootstrap peer.

If `signalator status` reports that `relaytor.sock` does not exist, the Bettor worker is stopped or is an older build without the local API. Update and restart it from the Bettor checkout:

```sh
cd ~/bettor
git pull
bettor -stop
./scripts/install.sh
bettor -interactive -bootstrap "$BETTOR_SEED"
```

Turn on mining with **M** and relay discovery with **V**, then press **Q** to leave the dashboard while the node keeps running. Use the same `-data` path as before if your Bettor node uses a custom data directory. Start Signalator in another terminal. If Bettor is using a custom data directory, point Signalator at its socket with `signalator -socket /path/to/bettor/control/relaytor.sock status`.

The running node keeps the Relaytor API available. Signalator does not start a Bettor worker or require the SOCKS proxy. Wait for Bettor to have a valid relay ticket and enough verified peers. Relaytor uses at least two hops on each side.

Run `signalator status` to see the local contact ID and whether the node currently has an identity and enough known peers. The full contact ID is also shown on the Signalator Overview screen; share that value with the other person. A Bettor libp2p peer ID is a different identifier and cannot be added as a Signalator contact. Readiness does not guarantee a route or a working directory relay. If the socket is absent after an upgrade, stop and restart the old Bettor worker so the new binary can create it.

## Commands and paths

Run `signalator` with no command to open the full-screen terminal interface. The home screen shows Bettor API connectivity, Relaytor readiness and your contact ID. Use arrow keys or **J/K** to move, **Enter** to open a screen, **R** to refresh status, and **Q** to quit. The interface has three areas:

- **Overview** shows your local Bettor connection and Relaytor readiness.
- **Contacts** adds contacts and creates private invite files for a selected contact. Press **A** to add a contact, **C**/**Enter** to create an invite, or **R** to ring the selected contact through their encrypted Bettor DHT inbox.
- **Calls** can actively scan your encrypted Bettor inbox for incoming calls or join using a shared invite file. The scan repeats until you accept, dismiss, or stop it.

While chatting, press **Enter** to send, **Esc** or type `/quit` to leave. The Bettor node continues running after the Signalator interface closes.

The full-screen interface starts only when standard input and output are terminals. In scripts and pipes, use the commands below:

| Command | Behavior |
| --- | --- |
| `signalator id` | Print the local Bettor contact ID. Share it over a trusted channel. |
| `signalator status` | Show the local contact ID and Relaytor readiness. |
| `signalator contact add NAME ID` | Save a nickname and ID. An existing nickname cannot be overwritten by this command. |
| `signalator contacts` | List saved aliases and their contact IDs. |
| `signalator invite CONTACT FILE` | Ask Bettor for an invite for a saved nickname or literal contact ID. Create a new file with owner-only permissions. |
| `signalator ring CONTACT` | Ring a saved contact through the Relaytor DHT inbox and open a live chat. |
| `signalator incoming` | Perform one DHT inbox scan and print a matching call invite, if found. |
| `signalator listen FILE` | Ask Bettor to publish the invite's live offer and wait for the intended contact. |
| `signalator join FILE` | Ask Bettor to look up an offer and join it. Only the invite recipient can authenticate as the joining contact. |

A conversation is live. Start the listener before joining and create a fresh invite for each call. The joiner can wait for an offer for up to three minutes, and the offer lasts about two minutes once published.

DHT inbox calls use an encrypted record under the recipient's stable Bettor contact ID. The record expires after two minutes and is fetched through a Relaytor circuit. The inbox supports one active call at a time; a newer ring replaces the previous pending request. Update and restart Bettor on both endpoints and DHT relay nodes. Older Bettor workers do not implement the inbox API or recognize its DHT namespace.

- Bettor defaults to `$XDG_DATA_HOME/bettor/control/relaytor.sock`, or `~/.local/share/bettor/control/relaytor.sock` without an absolute XDG data directory.
- Set `BETTOR_DATA` to the directory supplied to Bettor's `-data` flag, or use `signalator -socket /path/to/relaytor.sock …`.
- Signalator stores contacts under `$XDG_DATA_HOME/signalator/contacts`, or `~/.local/share/signalator/contacts`. Pass `-data DIR` to choose a different Signalator data directory. It is separate from Bettor's data.
- Signalator flags go before the command. Invite files may be copied over a channel you trust. Keep them private.

## Local API

The version 1 wire contract is newline-delimited UTF-8 JSON on a local Unix stream socket. Bettor creates the enclosing control directory with mode `0700` and the socket with mode `0600`. Access grants authority to use that Bettor profile's Relaytor identity.

Each connection starts with one request. `status`, `invite`, and `incoming` each return one event, then close.

```json
{"version":1,"action":"status"}
{"version":1,"type":"status","contact":"<bettor-contact-id>","ready":true}
{"version":1,"action":"invite","contact":"<recipient-id>"}
{"version":1,"type":"invite","invite":"<encoded-private-invite>"}
```

An incoming call request is one-shot:

```json
{"version":1,"action":"incoming"}
{"version":1,"type":"waiting","text":"No incoming calls found"}
```

When a call is waiting, Bettor returns `{"version":1,"type":"incoming","peer":"<caller-id>","invite":"<private-invite>"}`. An outgoing call starts with `{"version":1,"action":"ring","contact":"<recipient-id>"}` and then uses the regular chat events.

For a chat, send `{"version":1,"action":"listen","invite":"..."}` or use `"join"` for the recipient. The server can emit `waiting` events with a `text` field. Once the authenticated circuit is ready it emits `{"version":1,"type":"connected","peer":"<verified-id>"}`.

After `connected`, clients send `{"version":1,"action":"send","text":"hello"}`. Incoming text arrives as `{"version":1,"type":"message","text":"hello"}`. Messages are single-line UTF-8 text up to 4,096 bytes. Use `{"version":1,"action":"eof"}` to finish writing while continuing to receive. A `closed` event indicates the peer disconnected. An `error` event carries a `text` field and terminates the local session. Closing the local socket cancels the call.

## Development and tests

- `cmd/signalator/` contains the executable.
- `internal/app/` handles CLI commands and conversation display.
- `internal/api/` implements the Unix socket client.
- `internal/contacts/` stores the address book.

Run `go test -race ./...` for Signalator's tests. Bettor's optional cross-project test launches two Signalator binaries and passes messages through the Unix API, two Relaytor circuits, and a real Kademlia DHT over simulated links.

```sh
go build -o /tmp/signalator ./cmd/signalator
cd ../bettor
BETTOR_TEST_SIGNALATOR=/tmp/signalator ./scripts/test.sh -run TestSignalatorCLIOverRelaytor
```

Set `BETTOR_TEST_RANDOMX=1` on that test to use native RandomX at the simulation difficulty.

## Privacy and scope

Signalator currently supports one live conversation per invocation. Offline delivery, group chat, attachments, multi-device sync, and message history are outside this version. Bettor's end-to-end Relaytor TLS protects messages on the overlay. This local node can read them. Its entry relays see the IP addresses of their direct peers, and a meeting relay can observe the joined circuits and their timing. See [Bettor's Relaytor design](https://github.com/ipelmar/Bettor/blob/main/docs/README.md#relaytor-private-contacts).
