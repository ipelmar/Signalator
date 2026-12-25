#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "$0")/../.." && pwd)
demo_dir="$root/examples/local-demo"
bettor_source=${BETTOR_SOURCE_DIR:-"$root/../bettor"}
state=${BETTOR_DEMO_STATE:-"$demo_dir/state"}
network=bettor-local-demo
image=bettor-local-demo:latest
monerod=${BETTOR_DEMO_MONEROD:-}
uid=$(id -u)
gid=$(id -g)

names=(relay1 relay2 relay3 alice bob)
ips=(172.30.91.11 172.30.91.12 172.30.91.13 172.30.91.21 172.30.91.22)

usage() {
    cat <<'EOF'
Usage: ./examples/local-demo/demo.sh COMMAND [NODE]

  up           Build and start a five-node isolated Docker network
  status       Show node state
  ips          Show each node's Docker IP and Bettor peer ID
  logs [NODE]  Follow logs for all nodes or one node
  ui NODE      Open Signalator for alice or bob on the host
  shell NODE   Open a shell inside a running node
  down         Stop and remove demo containers and network

Set BETTOR_DEMO_MONEROD to use one Monero RPC URL instead of discovery.
Set BETTOR_DEMO_STATE to store node data somewhere other than the default.
Set BETTOR_SOURCE_DIR to the Bettor checkout if it is not at ../bettor.
EOF
}

require_docker() {
    command -v docker >/dev/null || { echo 'Docker is required.' >&2; exit 1; }
    docker info >/dev/null 2>&1 || { echo 'Docker daemon is not available.' >&2; exit 1; }
}

container_name() { printf 'bettor-demo-%s' "$1"; }

show_logs() {
    local node
    for node in "${names[@]}"; do
        local container
        container=$(container_name "$node")
        if docker container inspect "$container" >/dev/null 2>&1; then
            echo "===== $node ====="
            docker logs --tail 35 "$container" 2>&1 || true
        fi
    done
}

start_node() {
    local index=$1 name=${names[$1]} ip=${ips[$1]} seed=${2:-}
    local container
    container=$(container_name "$name")
    mkdir -p "$state/$name"
    chmod 700 "$state/$name"
    local args=(
        -data /data
        -listen /ip4/0.0.0.0/tcp/4001
        -advertise "/ip4/$ip/tcp/4001"
        -hops 2
        -monerod "$monerod"
    )
    if [[ -n $seed ]]; then
        args+=(-bootstrap "$seed")
    fi
    docker run -d \
        --name "$container" \
        --label app=bettor-local-demo \
        --network "$network" \
        --ip "$ip" \
        --user "$uid:$gid" \
        --mount "type=bind,src=$state/$name,dst=/data" \
        "$image" "${args[@]}" >/dev/null
    printf 'Started %-7s %s\n' "$name" "$ip"
}

wait_for_seed() {
    local container
    container=$(container_name relay1)
    for ((attempt=0; attempt<90; attempt++)); do
        if ! docker container inspect "$container" >/dev/null 2>&1; then
            echo 'Bootstrap node exited during startup.' >&2
            show_logs
            return 1
        fi
        local seed
        seed=$(docker logs "$container" 2>&1 | sed -nE 's/.*bootstrap address (\/ip4\/[^ ]+\/tcp\/[0-9]+\/p2p\/[A-Za-z0-9]+).*/\1/p' | head -n 1)
        if [[ -n $seed ]]; then
            printf '%s' "$seed"
            return 0
        fi
        sleep 1
    done
    echo 'Timed out waiting for the first Bettor node.' >&2
    show_logs
    return 1
}

wait_for_tickets() {
    local deadline=$((SECONDS + 240))
    while (( SECONDS < deadline )); do
        local ready=0 node container
        for node in "${names[@]}"; do
            container=$(container_name "$node")
            if docker logs "$container" 2>&1 | grep -q 'epoch identity .* ready'; then
                ((ready+=1))
            fi
        done
        if (( ready == ${#names[@]} )); then
            echo 'All five nodes have local-demo identities.'
            return 0
        fi
        printf '\rWaiting for demo tickets: %d/%d' "$ready" "${#names[@]}"
        sleep 2
    done
    printf '\nTimed out while waiting for demo identities.\n' >&2
    show_logs
    return 1
}

up() {
    require_docker
    if [[ ! -f "$bettor_source/go.mod" || ! -d "$bettor_source/src" ]]; then
        echo "Bettor source checkout not found at: $bettor_source" >&2
        echo 'Clone Bettor next to Signalator or set BETTOR_SOURCE_DIR.' >&2
        return 1
    fi
    local node container
    for node in "${names[@]}"; do
        container=$(container_name "$node")
        if docker container inspect "$container" >/dev/null 2>&1; then
            echo "Demo containers already exist. Run '$0 down' before starting again." >&2
            exit 1
        fi
    done
    mkdir -p "$state"
    chmod 700 "$state"
    docker build -f "$demo_dir/Dockerfile" -t "$image" "$bettor_source"
    docker network create --subnet 172.30.91.0/24 "$network" >/dev/null
    start_node 0
    local seed
    seed=$(wait_for_seed)
    for index in 1 2 3 4; do
        start_node "$index" "$seed"
    done
    wait_for_tickets
    echo
    echo 'Local Bettor demo is up. Node addresses:'
    ips
    cat <<EOF

Open Alice's Signalator:
  signalator -socket "$state/alice/control/circuits.sock" -data "$state/signalator-alice"

Open Bob's Signalator in another terminal:
  signalator -socket "$state/bob/control/circuits.sock" -data "$state/signalator-bob"

Share the IDs shown in each Overview. Add the other ID under Contacts, press R
on the caller's contact, then choose Calls → Scan for incoming calls on Bob.
Run '$0 down' to stop and remove every demo node and the Docker network.
EOF
}

status() {
    require_docker
    local node container stateText
    for node in "${names[@]}"; do
        container=$(container_name "$node")
        stateText=$(docker inspect -f '{{.State.Status}}' "$container" 2>/dev/null || printf 'not created')
        printf '%-8s %s\n' "$node" "$stateText"
    done
}

ips() {
    require_docker
    local index node container ip peer
    for index in "${!names[@]}"; do
        node=${names[$index]}
        container=$(container_name "$node")
        ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$network\").IPAddress}}" "$container" 2>/dev/null || true)
        peer=$(docker logs "$container" 2>&1 | sed -nE 's/.*bootstrap address .*\/p2p\/([A-Za-z0-9]+).*/\1/p' | head -n 1)
        printf '%-8s %-16s %s\n' "$node" "${ip:-stopped}" "${peer:-starting}"
    done
}

down() {
    require_docker
    local node container
    for node in "${names[@]}"; do
        container=$(container_name "$node")
        docker rm -f "$container" >/dev/null 2>&1 || true
    done
    docker network rm "$network" >/dev/null 2>&1 || true
    echo 'Local Bettor demo stopped. Node data is preserved in:'
    echo "  $state"
}

require_docker
case "${1:-help}" in
    up) up ;;
    status) status ;;
    ips) ips ;;
    logs)
        if [[ -n ${2:-} ]]; then
            docker logs -f "$(container_name "$2")"
        else
            for node in "${names[@]}"; do
                docker logs -f --tail 10 "$(container_name "$node")" &
            done
            wait
        fi
        ;;
    ui)
        case "${2:-}" in
            alice|bob) endpoint=$2 ;;
            *) echo "Choose 'alice' or 'bob': $0 ui alice" >&2; exit 2 ;;
        esac
        command -v signalator >/dev/null || {
            echo 'Signalator is not installed or is missing from PATH.' >&2
            exit 1
        }
        [[ $(docker inspect -f '{{.State.Running}}' "$(container_name "$endpoint")" 2>/dev/null || true) == true ]] || {
            echo "The $endpoint node is not running. Start the demo with '$0 up'." >&2
            exit 1
        }
        exec signalator \
            -socket "$state/$endpoint/control/circuits.sock" \
            -data "$state/signalator-$endpoint"
        ;;
    shell)
        [[ -n ${2:-} ]] || { echo "Use: $0 shell NODE" >&2; exit 2; }
        docker exec -it "$(container_name "$2")" /bin/sh
        ;;
    down) down ;;
    help|-h|--help) usage ;;
    *) usage >&2; exit 2 ;;
esac
