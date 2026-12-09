#!/bin/sh
# down.sh <work>: stops the hub up.sh started in <work> and the nodes it ran,
# with the agents of the nodes' sessions. Nothing runs after, or before.
set -eu
work=$(cd "$1" && pwd)
if [ -e "$work/port" ]; then
	# The hub listening on the port, if it is still the one up.sh built.
	pid=$(ss -Htlnp "sport = :$(cat "$work/port")" | grep -o 'pid=[0-9]*' | cut -d= -f2)
	if [ -n "$pid" ] && [ "$(readlink "/proc/$pid/exe")" = "$work/bin/trizano-carbon" ]; then
		kill "$pid"
		while kill -0 "$pid" 2>/dev/null; do sleep 0.1; done
	fi
	rm "$work/port"
fi
if [ -S "$work/state/node/run/node.sock" ]; then
	HOME=$work/state/home "$work/bin/trizano-h3" stop --root "$work/state/node"
fi
if [ -S "$work/state/node2/run/node.sock" ]; then
	HOME=$work/state/home2 "$work/bin/trizano-h3" stop --root "$work/state/node2"
fi
rm -f "$work/second-node"
