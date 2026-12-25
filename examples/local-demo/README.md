# Local Relaytor demonstration

This starts five real Bettor processes in Docker with separate private IPs: three relay candidates and Alice and Bob. Signalator stays on the host and connects to Alice's or Bob's local Relaytor API socket through a private bind mount. The Docker network does not publish node ports to the host or the public Internet.

The demo image is built with Bettor's `localdemo` tag. It lowers ticket work difficulty so identities appear quickly. These tickets are intentionally incompatible with normal Bettor builds. Keep the demo network isolated and never use its image or tickets as production nodes. Normal builds keep the regular Monero-relative ticket target.

## Requirements

- Docker Engine with permission to run containers and create a bridge network
- Go 1.25.7 or newer on the host for Signalator
- Internet access from containers to obtain Monero headers, Go modules, and the pinned RandomX source on the first image build
- An installed Signalator binary on the host

Set `BETTOR_DEMO_MONEROD` to use one trusted Monero RPC URL instead of automatic public node discovery. The URL must be reachable from the containers.

## Start the environment

From the Signalator checkout, run:

```sh
./examples/local-demo/demo.sh up
```

The first run builds the demo image and takes longer. Later starts reuse Docker's build cache. The script waits for all five local-demo identities, then prints each node's Docker IP and libp2p peer ID.

The script expects a Bettor checkout at `../bettor`, next to Signalator. To use a different location, set `BETTOR_SOURCE_DIR=/path/to/bettor` before running it. This keeps the demo and its user instructions in Signalator while Bettor remains an independently built dependency.

You can inspect the network at any time:

```sh
./examples/local-demo/demo.sh status
./examples/local-demo/demo.sh ips
./examples/local-demo/demo.sh logs alice
```

Open either chat UI with the same script:

```sh
./examples/local-demo/demo.sh ui alice
./examples/local-demo/demo.sh ui bob
```

Press `Q` in Signalator to leave that UI. This leaves the Bettor nodes running,
so the other endpoint and established calls stay up. Run `demo.sh down` when you
want to stop the whole demo network.

The assigned addresses are stable for this demo network:

| Node | Docker IP | Role |
| --- | --- | --- |
| `relay1` | `172.30.91.11` | Bootstrap and relay |
| `relay2` | `172.30.91.12` | Relay |
| `relay3` | `172.30.91.13` | Relay |
| `alice` | `172.30.91.21` | Chat endpoint |
| `bob` | `172.30.91.22` | Chat endpoint |

## Make a call

Open Alice and Bob in separate host terminals with `demo.sh ui alice` and
`demo.sh ui bob`, or use these direct commands. The paths are printed by
`demo.sh up` and can be copied from here:

```sh
signalator -socket "$PWD/examples/local-demo/state/alice/control/relaytor.sock" -data "$PWD/examples/local-demo/state/signalator-alice"
```

```sh
signalator -socket "$PWD/examples/local-demo/state/bob/control/relaytor.sock" -data "$PWD/examples/local-demo/state/signalator-bob"
```

Use the **Overview** screen to copy each contact ID. In Alice's Signalator, add Bob's ID under **Contacts** and press **R** on Bob. In Bob's Signalator, open **Calls → Scan for incoming calls**, then press **Enter** when Alice's call appears. The call notice is polled through Bettor circuits, and accepting builds the regular two-sided Relaytor call.

If Signalator is installed in a different checkout or you set `BETTOR_DEMO_STATE`, use the socket paths printed by the script. To inspect a container directly, run `./examples/local-demo/demo.sh shell alice`.

## Stop the environment

```sh
./examples/local-demo/demo.sh down
```

This stops and removes the five containers and private Docker network. It preserves the node keys and logs in `examples/local-demo/state` so the same demo identities return next time. Remove that directory manually if you want new identities.
