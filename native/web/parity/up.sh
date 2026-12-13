#!/bin/sh
# up.sh <work>: builds this worktree's hub, node, web client and native
# client (with the parity tag), starts a throwaway hub with fake agents on a
# free port, seeds it with sessions and signs a browser in. What shoot.mjs
# needs it leaves in <work>: port, seed.json and signin.json.
#
# With PARITY_SECOND_NODE set, a second node, "Mac mini 二号", joins the hub
# and runs beside the first, for the scenes that need two machines online (the
# add-workspace dialog's step of choosing one); it changes what other scenes
# show, so run those without it.
#
# Builds stay in <work> and are skipped while their sources are older; the
# hub's state starts empty every time. Needs PLAYWRIGHT_CORE, and in a
# worktree without web/node_modules, LINK_NODE_MODULES (see README.md).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
work=$(mkdir -p "$1" && cd "$1" && pwd)
export PATH=/usr/local/go/bin:$HOME/go/bin:/opt/node24/bin:$PATH CGO_ENABLED=0
"$here/down.sh" "$work"
mkdir -p "$work/bin" "$work/fakebin" "$work/stamp"
cd "$repo"

# stale <output> <source>...: whether output is missing or older than a
# file of the sources, outside the web build and this bench.
stale() {
	out=$1
	shift
	[ ! -e "$out" ] || [ -n "$(find "$@" \( -path server/hub/webui/dist -o -path native/web/parity \) -prune -o -newer "$out" -print -quit)" ]
}
step() { printf '%s %s\n' "$(date +%T)" "$*"; }

dist=server/hub/webui/dist
if [ ! -e web/node_modules/.bin/vite ]; then
	"${LINK_NODE_MODULES:?没有 web/node_modules：把 LINK_NODE_MODULES 设为建软链的脚本}" "$repo"
fi
if stale "$dist/index.html" web/src web/index.html web/vite.config.ts packages/proto-ts/src; then
	step build web
	(cd web && ./node_modules/.bin/vite build --logLevel warn)
fi
# The stamp tells this build from one without the parity tag, as make build
# leaves in native/web/dist.
if stale "$work/stamp/native" native server/gen; then
	step build native
	native/web/build.sh --parity
	touch "$work/stamp/native"
fi
# The web build empties dist, native/ with it.
if stale "$dist/native/app.wasm.gz" native/web/dist/app.wasm; then
	mkdir -p "$dist/native/vendor"
	cp -r native/web/dist/index.html native/web/dist/wasm_exec.js native/web/dist/xterm native/web/dist/fonts native/web/dist/embed "$dist/native/"
	gzip -1n < native/web/dist/vendor/mermaid.min.js > "$dist/native/vendor/mermaid.min.js.gz"
	gzip -1n < native/web/dist/vendor/tex-svg.js > "$dist/native/vendor/tex-svg.js.gz"
	# Fastest: the hub serves it to this machine only.
	gzip -1n < native/web/dist/app.wasm > "$dist/native/app.wasm.gz"
fi
if stale "$work/bin/trizano-carbon" server "$dist/index.html" "$dist/native/app.wasm.gz"; then
	step build hub
	(cd server && go build -tags embedweb -o "$work/bin/trizano-carbon" ./cmd/trizano-carbon)
fi
if stale "$work/bin/trizano-h3" server/cmd server/node server/internal server/gen; then
	step build node
	(cd server && go build -o "$work/bin/trizano-h3" ./cmd/trizano-h3)
fi
for fake in claude codex; do
	if stale "$work/fakebin/$fake" "server/hub/testdata/fake$fake"; then
		step build "fake $fake"
		(cd server && go build -o "$work/fakebin/$fake" "./hub/testdata/fake$fake")
	fi
done

# The first free port from 47940: in the 479xx of the hub's own 47900, past
# the ports just above it that hubs run for development take.
port=$(seq 47940 47989 | while read -r p; do
	ss -Htln "sport = :$p" | grep -q . || { echo "$p"; break; }
done)
state=$work/state
rm -rf "$state"
mkdir -p "$state/home"
echo "$port" > "$work/port"
step "start hub at http://localhost:$port"
(cd "$state" && HOME=$state/home PATH=$work/fakebin:$PATH setsid -f "$work/bin/trizano-carbon" --listen "127.0.0.1:$port" \
	--data "$state/data" --node-root "$state/node" --node-bin "$work/bin/trizano-h3" \
	> "$work/hub.log" 2>&1 < /dev/null)
# Up to a minute for the hub and its node, which start in seconds.
i=0
until [ -S "$state/node/run/node.sock" ] && curl -fso /dev/null "http://127.0.0.1:$port/"; do
	i=$((i + 1))
	[ $i -lt 300 ] || { tail "$work/hub.log"; exit 1; }
	sleep 0.2
done

step seed
node "$here/seed.mjs" "$state"
if [ -n "${PARITY_SECOND_NODE:-}" ]; then
	step "second node"
	mkdir -p "$state/home2"
	(cd "$state" && HOME=$state/home2 PATH=$work/fakebin:$PATH "$work/bin/trizano-h3" join --root "$state/node2" --title "Mac mini 二号" "http://127.0.0.1:$port" \
		> "$work/join.log" 2>&1 < /dev/null &)
	# The code it shows is what the hub's operator approves.
	i=0
	until code=$(grep -o '验证码: *[0-9]*' "$work/join.log" | grep -o '[0-9]*$') && [ -n "$code" ]; do
		i=$((i + 1))
		[ $i -lt 150 ] || { cat "$work/join.log"; exit 1; }
		sleep 0.2
	done
	"$work/bin/trizano-carbon" approve --data "$state/data" "$code"
	until grep -q '注册成功' "$work/join.log"; do sleep 0.2; done
	(cd "$state" && HOME=$state/home2 PATH=$work/fakebin:$PATH setsid -f "$work/bin/trizano-h3" serve --root "$state/node2" > "$work/node2.log" 2>&1 < /dev/null)
	until [ -S "$state/node2/run/node.sock" ]; do sleep 0.2; done
	# Up to ten seconds for the hub to list it online.
	sleep 3
	touch "$work/second-node"
fi
step sign in
node "$here/signin.mjs" "$work"
step ready
