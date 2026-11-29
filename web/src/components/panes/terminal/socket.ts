import { create, fromBinary, toBinary } from "@bufbuild/protobuf";

import {
  AttachTerminalRequestSchema,
  AttachTerminalResponseSchema,
  AttachTerminalStartSchema,
  type AttachTerminalRequest,
  type TerminalSize,
} from "@molchuan/proto/node/v1/terminal";

const MIN_BACKOFF_MS = 500;
const MAX_BACKOFF_MS = 8_000;

export interface TerminalSink {
  /** The size of the screen, sent when (re)attaching. */
  size(): TerminalSize;
  /** Replaces the screen with the terminal's recent output. */
  snapshot(data: Uint8Array): void;
  output(data: Uint8Array): void;
  exited(code: number): void;
}

export interface TerminalSocket {
  input(data: Uint8Array): void;
  resize(size: TerminalSize): void;
  close(): void;
}

/**
 * Attaches to a terminal over the WebSocket the hub bridges to the node's
 * AttachTerminal stream, and reattaches after the connection drops until the
 * shell exits or close is called. Each reattach starts from a snapshot.
 */
export function attachTerminal(nodeId: string, name: string, sink: TerminalSink): TerminalSocket {
  const url = new URL(`/nodes/${nodeId}/molchuan.node.v1.TerminalService/AttachTerminal`, window.location.href);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  let ws: WebSocket;
  let done = false;
  let backoff = MIN_BACKOFF_MS;

  const send = (kind: AttachTerminalRequest["kind"]) => {
    if (ws.readyState === WebSocket.OPEN) ws.send(toBinary(AttachTerminalRequestSchema, create(AttachTerminalRequestSchema, { kind })));
  };

  const open = () => {
    ws = new WebSocket(url);
    ws.binaryType = "arraybuffer";
    ws.onopen = () => send({ case: "start", value: create(AttachTerminalStartSchema, { name, size: sink.size() }) });
    ws.onmessage = (e: MessageEvent<ArrayBuffer>) => {
      const res = fromBinary(AttachTerminalResponseSchema, new Uint8Array(e.data));
      switch (res.kind.case) {
        case "snapshot":
          backoff = MIN_BACKOFF_MS;
          sink.snapshot(res.kind.value);
          return;
        case "output":
          sink.output(res.kind.value);
          return;
        case "exited":
          done = true;
          sink.exited(res.kind.value.exitCode);
          return;
      }
    };
    ws.onclose = () => {
      if (done) return;
      setTimeout(() => !done && open(), backoff);
      backoff = Math.min(backoff * 2, MAX_BACKOFF_MS);
    };
  };
  open();

  return {
    input: (data) => send({ case: "input", value: data }),
    resize: (size) => send({ case: "resize", value: size }),
    close: () => {
      done = true;
      ws.close();
    },
  };
}
