# Routor technical guide

Routor is a separate Go application. It uses the Relaytor Go module, which connects to an already running local Bettor node over an owner-only Unix socket. Routor has no dependency on Bettor's Go packages. Bettor owns work identities, peer discovery, circuits, and directory primitives. Relaytor owns contact identities, authenticated encryption, ordered byte streams, and path recovery. Routor owns chat input, display, and the address book.

## Start Bettor

For a local five-node Docker walkthrough with two Routor endpoints and three relay candidates, use the [local Relaytor demo](../examples/local-demo/README.md).

Install the current [Bettor release from source](https://github.com/ipelmar/Bettor#quick-install) on both machines. Use a network with Relaytor-capable relays and a reachable bootstrap peer.

If `routor status` reports that `circuits.sock` does not exist, the Bettor worker is stopped or is an older build without the local API. Update and restart it from the Bettor checkout:

```sh
cd ~/bettor
git pull
bettor -stop
./scripts/install.sh
bettor -interactive -bootstrap "$BETTOR_SEED"
```

Turn on mining with **M** and relay discovery with **V**, then press **Q** to leave the dashboard while the node keeps running. Use the same `-data` path as before if your Bettor node uses a custom data directory. Start Routor in another terminal. If Bettor is using a custom data directory, point Routor at its socket with `routor -socket /path/to/bettor/control/circuits.sock status`.

The running node keeps the Bettor local stream API available. Routor does not start a Bettor worker or require the SOCKS proxy. Wait for Bettor to have a valid relay ticket and enough verified peers. Relaytor uses at least two hops on each side.

Run `routor status` to see the local contact ID and whether the node currently has an identity and enough known peers. The full contact ID is also shown on the Routor Overview screen; share that value with the other person. A Bettor libp2p peer ID is a different identifier and cannot be added as a Routor contact. Readiness does not guarantee a route or a working directory relay. If the socket is absent after an upgrade, stop and restart the old Bettor worker so the new binary can create it.

## Commands and paths

Run `routor` with no command to open the full-screen terminal interface. The home screen shows Bettor API connectivity, Relaytor readiness and your contact ID. Use arrow keys or **J/K** to move, **Enter** to open a screen, **R** to refresh status, and **Q** to quit. The interface has three areas:

- **Overview** shows your local Bettor connection and Relaytor readiness.
- **Contacts** adds contacts and creates private invite files for a selected contact. Press **A** to add a contact, **C**/**Enter** to create an invite, or **R** to ring the selected contact through their encrypted Bettor DHT inbox.
- **Calls** can actively scan your encrypted Bettor inbox for incoming calls or join using a shared invite file. The scan repeats until you accept, dismiss, or stop it.

While chatting, press **Enter** to send, **Esc** or type `/quit` to leave. The Bettor node continues running after the Routor interface closes.

Routor saves sent and received messages as they arrive. Conversation history is keyed by the authenticated Relaytor contact ID, so it appears again when you call that person later, including after restarting Routor. History stays on this machine under `$XDG_DATA_HOME/routor/history` (normally `~/.local/share/routor/history`) with owner-only file permissions. It is plain local data and is not synced or encrypted at rest.

The full-screen interface starts only when standard input and output are terminals. In scripts and pipes, use the commands below. These call the same Relaytor library API as the interactive interface:

| Command | Behavior |
| --- | --- |
| `routor id` | Print the local Relaytor contact ID. Share it over a trusted channel. |
| `routor status` | Show the local contact ID and Relaytor readiness. |
| `routor contact add NAME ID` | Save a nickname and ID. An existing nickname cannot be overwritten by this command. |
| `routor contacts` | List saved aliases and their contact IDs. |
| `routor invite CONTACT FILE` | Create a Relaytor invite for a saved nickname or literal contact ID. Create a new file with owner-only permissions. |
| `routor ring CONTACT` | Ring a saved contact through the Relaytor DHT inbox and open a live chat. |
| `routor incoming` | Perform one DHT inbox scan and print a matching call invite, if found. |
| `routor listen FILE` | Ask Relaytor to publish prepared receive routes and wait for the intended contact. |
| `routor join FILE` | Ask Relaytor to look up receive routes and join it. Only the invite recipient can authenticate as the joining contact. |

A conversation is live. Start the listener before joining and create a fresh invite for each call. The joiner can wait for an offer for up to three minutes, and the offer lasts about two minutes once published.

DHT inbox calls use an encrypted record under the recipient's stable Relaytor contact ID. The record expires after two minutes and is fetched through a Relaytor circuit. The inbox supports one active call at a time; a newer ring replaces the previous pending request. Update and restart Bettor on both endpoints and DHT relay nodes. Older Bettor workers must be upgraded to the version 3 circuit API.

- Bettor defaults to `$XDG_DATA_HOME/bettor/control/circuits.sock`, or `~/.local/share/bettor/control/circuits.sock` without an absolute XDG data directory.
- Set `BETTOR_DATA` to the directory supplied to Bettor's `-data` flag, or use `routor -socket /path/to/circuits.sock …`.
- Routor stores contacts under `$XDG_DATA_HOME/routor/contacts` and chat history under `$XDG_DATA_HOME/routor/history`, or below `~/.local/share/routor` by default. Pass `-data DIR` to choose a different Routor data directory. It is separate from Bettor's data.
- Routor flags go before the command. Invite files may be copied over a channel you trust. Keep them private.

## Relaytor library and recovery

The Go import is `github.com/ipelmar/Relaytor/src/relaytor`. Routor calls `Status`, `CreateInvite`, `Incoming`, `Call`, `Listen`, and `Accept`. Successful calls return a `Session` implementing `net.Conn`.

Relaytor prepares three paths per direction before returning a session. Each sending path traverses an outgoing Bettor circuit and the peer's prepared receive chain. The chat interface reports when standby paths are ready, being restored, or when the connection is recovering. Routor keeps the same session handle while Relaytor replaces broken routes and retransmits unacknowledged data without duplicate delivery.

Update and restart Bettor before using this release: it requires the **version 3 primitive API**, not the old contact-level socket protocol. Existing contact IDs are preserved by using the previous `relaytor.seed` file. Relaytor reads the seed directly; Bettor no longer loads it. The chat process therefore needs read access to the data directory, normally provided by running both under the same user. Custom integrations can set `Client.IdentityPath`.

Live session state is held in memory, so process restarts require a new call. Chat messages are saved locally as they arrive. When all paths remain unavailable for 90 seconds, the session fails. Independent circuits can share relays; three routes do not guarantee three independent failures. See the [Relaytor guide](https://github.com/ipelmar/Relaytor/blob/main/docs/README.md).

## Development and tests

- `src/cmd/routor/` contains the executable.
- `src/internal/app/` handles CLI commands and conversation display.
- The Relaytor Go module provides Routor's Bettor socket client and byte-stream session.
- `src/internal/contacts/` stores the address book.
- `src/internal/history/` stores local conversation messages by Relaytor contact ID.

Tests live in `tests/testdata/`. Run `./scripts/test.sh` for Routor's tests; the script maps them into the app package with a temporary Go overlay. Plain `go test ./...` does not include these files. Bettor's optional cross-project test launches two Routor binaries and passes messages through the Relaytor library, two Bettor circuits, and a real Kademlia DHT over simulated links.

```sh
go build -o /tmp/routor ./src/cmd/routor
cd ../bettor
BETTOR_TEST_SIGNALATOR=/tmp/routor ./scripts/test.sh -run TestRoutorCLIOverRelaytor
```

Set `BETTOR_TEST_RANDOMX=1` on that test to use native RandomX at the simulation difficulty.

## Privacy and scope

Routor currently supports one live conversation per invocation. Offline delivery, group chat, attachments, and multi-device sync are outside this version. Conversation history is plaintext on the local filesystem, protected by owner-only permissions. Relaytor's end-to-end TLS protects messages before they reach Bettor. The chat process holds the keys; the Bettor primitive stream carries ciphertext. Each entry relay sees the network address of its direct peer, and relays on attached paths may correlate timing. The contact ID API does not expose the other endpoint's IP. See [Relaytor's privacy and limits](https://github.com/ipelmar/Relaytor/blob/main/docs/README.md#privacy-and-limitations).
