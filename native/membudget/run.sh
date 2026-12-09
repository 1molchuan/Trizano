#!/bin/sh
# run.sh <work>: the desktop program's memory budget. Builds this worktree's
# hub, node, fake agents and desktop program (with MyGo's automation socket),
# starts a throwaway hub on a free port, seeds it (parity's seed and bulk.mjs),
# runs the program in a container on a 1920×1200 virtual screen, pairs it,
# walks route.mjs and compares each station with budget.json; then stops it
# all. Exits 1 when a station is over its budget. Builds and the hub's state
# stay in <work>; needs Docker, Go and Node 22 or later.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
work=$(mkdir -p "$1" && cd "$1" && pwd)
export PATH=/usr/local/go/bin:$HOME/go/bin:/opt/node24/bin:$PATH CGO_ENABLED=0
image=trizano-membudget:1
container=trizano-membudget-$(basename "$work")
step() { printf '%s %s\n' "$(date +%T)" "$*"; }
"$here/down.sh" "$work"
trap '"$here/down.sh" "$work"' EXIT
mkdir -p "$work/bin" "$work/fakebin" "$work/run" "$work/data"

step build
cd "$repo/server"
go build -o "$work/bin/trizano-carbon" ./cmd/trizano-carbon
go build -o "$work/bin/trizano-h3" ./cmd/trizano-h3
for fake in claude codex; do go build -o "$work/fakebin/$fake" "./hub/testdata/fake$fake"; done
# The automation socket, which release builds leave out, through an overlay:
# nothing is written into the worktree.
printf 'package main\n\nimport _ "github.com/egoist/mygo/plugins/automation"\n' > "$work/automation.go"
printf '{"Replace": {"%s/desktop-go/cmd/trizano/zz_membudget.go": "%s/automation.go"}}' "$repo" "$work" > "$work/overlay.json"
(cd "$repo/desktop-go" && go build -overlay "$work/overlay.json" -ldflags "-s -w" -o "$work/bin/trizano" ./cmd/trizano)
docker image inspect "$image" > /dev/null 2>&1 || docker build --network host -t "$image" "$here"

# The first free port of 47990-47999, past those parity's hubs take.
port=$(seq 47990 47999 | while read -r p; do
	ss -Htln "sport = :$p" | grep -q . || { echo "$p"; break; }
done)
state=$work/state
rm -rf "$state" "$work/data"/* "$work/run"/*
mkdir -p "$state/home"
echo "$port" > "$work/port"
step "start hub at http://127.0.0.1:$port"
(cd "$state" && HOME=$state/home PATH=$work/fakebin:$PATH setsid -f "$work/bin/trizano-carbon" --listen "127.0.0.1:$port" \
	--data "$state/data" --node-root "$state/node" --node-bin "$work/bin/trizano-h3" > "$work/hub.log" 2>&1 < /dev/null)
i=0
until [ -S "$state/node/run/node.sock" ] && curl -fso /dev/null "http://127.0.0.1:$port/"; do
	i=$((i + 1))
	[ $i -lt 300 ] || { tail "$work/hub.log"; exit 1; }
	sleep 0.2
done
step seed
node "$repo/native/web/parity/seed.mjs" "$state" > /dev/null
node "$here/bulk.mjs" "$state" "${SMALL_SESSIONS:-120}" "${LONG_TURNS:-300}"

step "start the program"
docker run -d --rm --name "$container" --network host -v "$work/bin/trizano":/app/trizano:ro -v "$work/run":/run/membudget \
	-v "$work/data":/data -e XDG_DATA_HOME=/data -e MYGO_AUTOMATION=/run/membudget/auto.sock -e TRIZANO_MEMPROFILE "$image" sh -c '
	Xvfb :1 -screen 0 1920x1200x24 > /dev/null 2>&1 &
	sleep 1
	DISPLAY=:1 exec /app/trizano > /run/membudget/program.log 2>&1' > /dev/null
i=0
until [ -S "$work/run/auto.sock" ]; do
	i=$((i + 1))
	[ $i -lt 100 ] || { echo "the program has no automation socket"; exit 1; }
	sleep 0.2
done
pid=$(docker top "$container" -eo pid,comm | awk '$2 == "trizano" { print $1 }')
node "$here/pair.mjs" "$work"
step route
CONTAINER=$container node "$here/route.mjs" "$work" "$pid" "$here/budget.json"
