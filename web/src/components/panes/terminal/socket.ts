import { create, fromBinary, toBinary } from "@bufbuild/protobuf";

import {
  AttachTerminalRequestSchema,
  AttachTerminalResponseSchema,
  AttachTerminalStartSchema,
  type AttachTerminalRequest,
  type TerminalSize,
} from "@trizano/proto/node/v1/terminal";

import { logStep } from "~/components/panes/terminal/timing";

const MIN_BACKOFF_MS = 500;
const MAX_BACKOFF_MS = 8_000;
/** How long the first attempt waits for the WebSocket to open, and then for the snapshot. */
const HANDSHAKE_MS = 8_000;
const SNAPSHOT_MS = 10_000;
/** How many times as long an attempt waits at most, after others timed out. */
const MAX_PATIENCE = 4;
/** Close codes the hub gives a request that fails the same way each time (4400 + the HTTP status), and 1000 when the stream ended. */
const NORMAL_CLOSURE = 1000;
const PERMANENT_MIN = 4400;
const PERMANENT_MAX = 4499;

/** How the connection to the terminal stands: attached, trying to (again, after a drop or a timeout), or given up on with why. */
export type TerminalStatus =
  | { kind: "connecting" }
  | { kind: "attached" }
  | { kind: "reconnecting"; timedOut: boolean }
  | { kind: "closed"; reason: string };

export interface TerminalSink {
  /** The size of the screen, sent when (re)attaching. */
  size(): TerminalSize;
  /** Replaces the screen with the terminal's recent output. */
  snapshot(data: Uint8Array): void;
  output(data: Uint8Array): void;
  exited(code: number): void;
  status(status: TerminalStatus): void;
}

export interface TerminalSocket {
  input(data: Uint8Array): void;
  /** Whether input goes out now, instead of waiting for the snapshot. */
  attached(): boolean;
  resize(size: TerminalSize): void;
  /** Attaches again now, instead of after the backoff or once the hub closed it for good. */
  retry(): void;
  close(): void;
}

/** Whether the hub closed the socket for good: the stream ended, or the request will fail again (no such terminal, refused). */
export function closedForGood(code: number): boolean {
  return code === NORMAL_CLOSURE || (code >= PERMANENT_MIN && code <= PERMANENT_MAX);
}

/**
 * Attaches to a terminal over the WebSocket the hub bridges to the node's
 * AttachTerminal stream once ready settles (the screen has its size), and
 * reattaches after the connection drops or a step of attaching takes too
 * long, until the shell exits, the hub closes it for good or close is
 * called. Each reattach is to the same terminal and starts from a snapshot,
 * empty or not. Input typed or sent while not attached waits for the
 * snapshot: an attempt given up on has sent none, so none is lost with it or
 * sent twice. A resize meanwhile is carried by the start. A device signed
 * out is unmounted by the app, which closes the socket.
 */
export function attachTerminal(nodeId: string, name: string, sink: TerminalSink, ready: Promise<unknown>): TerminalSocket {
  const url = new URL(`/nodes/${nodeId}/trizano.node.v1.TerminalService/AttachTerminal`, window.location.href);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  // The connection in use; the events of any other are of one given up on.
  let ws: WebSocket | undefined;
  let attached = false;
  let started = false; // ready settled: the screen has a size to attach with
  let closed = false;
  let ended = false; // the hub closed it for good, until retry
  let exited = false;
  let backoff = MIN_BACKOFF_MS;
  // Doubled by each timeout in a row: a link too slow for a long snapshot gets through in the end.
  let patience = 1;
  let attempt = 0;
  let retry: ReturnType<typeof setTimeout> | undefined;
  let deadline: ReturnType<typeof setTimeout> | undefined;
  const waiting: Uint8Array[] = [];

  const frame = (kind: AttachTerminalRequest["kind"]) => toBinary(AttachTerminalRequestSchema, create(AttachTerminalRequestSchema, { kind }));

  /** Lets go of the connection in use, without waiting for its close event: on a dead link that takes minutes. */
  const abandon = () => {
    clearTimeout(retry);
    clearTimeout(deadline);
    attached = false;
    const socket = ws;
    ws = undefined;
    socket?.close();
  };

  const reconnect = (timedOut: boolean) => {
    abandon();
    sink.status({ kind: "reconnecting", timedOut });
    retry = setTimeout(open, backoff);
    backoff = Math.min(backoff * 2, MAX_BACKOFF_MS);
  };

  const open = () => {
    const label = `${name} #${++attempt}`;
    let since = performance.now();
    const expect = (step: string, ms: number) => {
      clearTimeout(deadline);
      deadline = setTimeout(() => {
        logStep(label, `${step} timed out`, since);
        patience = Math.min(patience * 2, MAX_PATIENCE);
        reconnect(true);
      }, ms * patience);
    };
    const socket = new WebSocket(url);
    ws = socket;
    socket.binaryType = "arraybuffer";
    expect("handshake", HANDSHAKE_MS);
    socket.onopen = () => {
      if (ws !== socket) return;
      logStep(label, "handshake", since);
      since = performance.now();
      expect("snapshot", SNAPSHOT_MS);
      socket.send(frame({ case: "start", value: create(AttachTerminalStartSchema, { name, size: sink.size() }) }));
    };
    socket.onmessage = (e: MessageEvent<ArrayBuffer>) => {
      if (ws !== socket) return;
      const res = fromBinary(AttachTerminalResponseSchema, new Uint8Array(e.data));
      switch (res.kind.case) {
        case "snapshot":
          clearTimeout(deadline);
          logStep(label, `snapshot (${res.kind.value.length} bytes)`, since);
          backoff = MIN_BACKOFF_MS;
          patience = 1;
          attached = true;
          sink.status({ kind: "attached" });
          sink.snapshot(res.kind.value);
          for (const data of waiting.splice(0)) socket.send(frame({ case: "input", value: data }));
          return;
        case "output":
          sink.output(res.kind.value);
          return;
        case "exited":
          exited = true;
          sink.exited(res.kind.value.exitCode);
          return;
      }
    };
    socket.onclose = (e) => {
      if (ws !== socket || exited) return;
      logStep(label, `closed with ${e.code}`, since);
      if (closedForGood(e.code)) {
        abandon();
        ended = true;
        waiting.length = 0;
        sink.status({ kind: "closed", reason: e.reason || "终端连接已结束" });
        return;
      }
      reconnect(false);
    };
  };
  void ready.then(() => {
    if (closed) return;
    started = true;
    sink.status({ kind: "connecting" });
    open();
  });

  const live = () => attached && ws!.readyState === WebSocket.OPEN;

  return {
    attached: live,
    input: (data) => {
      if (live()) ws!.send(frame({ case: "input", value: data }));
      else if (!ended) waiting.push(data);
    },
    resize: (size) => {
      // Open means started: the start went out in the open event.
      if (ws?.readyState === WebSocket.OPEN) ws.send(frame({ case: "resize", value: size }));
    },
    retry: () => {
      if (!started || closed || attached) return;
      abandon();
      ended = false;
      backoff = MIN_BACKOFF_MS;
      sink.status({ kind: "reconnecting", timedOut: patience > 1 });
      open();
    },
    close: () => {
      closed = true;
      abandon();
    },
  };
}
