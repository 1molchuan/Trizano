#!/bin/sh
# down.sh <work>: stops what run.sh started there: the program's container,
# the hub, its node and the node's terminals.
work=$(cd "$1" 2> /dev/null && pwd) || exit 0
docker rm -f "trizano-membudget-$(basename "$work")" > /dev/null 2>&1
if [ -e "$work/port" ]; then
	pid=$(ss -Htlnp "sport = :$(cat "$work/port")" | grep -o 'pid=[0-9]*' | cut -d= -f2)
	if [ -n "$pid" ] && [ "$(readlink "/proc/$pid/exe")" = "$work/bin/trizano-carbon" ]; then
		kill "$pid"
		while kill -0 "$pid" 2> /dev/null; do sleep 0.1; done
	fi
	rm "$work/port"
fi
if [ -S "$work/state/node/run/node.sock" ]; then
	HOME=$work/state/home "$work/bin/trizano-h3" stop --root "$work/state/node"
fi
# The node's terminals run in a tmux server of its own.
for pid in $(pgrep -f "tmux.*-S $work/state/node/"); do kill "$pid"; done
exit 0
