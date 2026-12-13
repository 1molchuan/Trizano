// What waits for the owner at the hub, made as a device or a node does, for
// the scenes of the notice cards: a pairing of a device key and an enrollment
// of a node key, each started and, unless left unproven, proven by signing the
// hub's challenge. The hub lists them to the signed-in clients, which show a
// card for each. cleanup refuses whatever is left, as the scenes must leave
// the hub as they found it.
import { createHash, createSign, generateKeyPairSync, randomBytes } from "node:crypto";

const b64url = (b) => Buffer.from(b).toString("base64url");

async function call(hub, service, method, body, request) {
  const url = `${hub}/trizano.hub.v1.${service}/${method}`;
  const res = request
    ? await request.post(url, { data: body })
    : await fetch(url, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
  if (request ? !res.ok() : !res.ok) throw new Error(`${method}: ${request ? res.status() : res.status} ${await res.text()}`);
  return res.json();
}

function key() {
  const { publicKey, privateKey } = generateKeyPairSync("ec", { namedCurve: "P-256" });
  return { spki: publicKey.export({ type: "spki", format: "der" }), privateKey };
}

const sign = (privateKey, message) => createSign("sha256").update(message).sign({ key: privateKey, dsaEncoding: "der" });

/** A device key asks to be paired; proven says whether it signs the challenge. */
export async function pairing(hub, { title, proven }) {
  const { spki, privateKey } = key();
  const start = await call(hub, "AuthService", "StartPairing", { title, deviceKey: spki.toString("base64") });
  if (proven) {
    const challenge = Buffer.from(start.challenge, "base64");
    const signature = sign(privateKey, `trizano-pair-v1\n${start.pairing}\n${b64url(challenge)}`);
    await call(hub, "AuthService", "FinishPairing", { pairing: start.pairing, signature: signature.toString("base64") });
  }
}

/** A node (or an entry, with role "ENROLLMENT_ROLE_ENTRY") asks to be let in. */
export async function enrollment(hub, { title, metadata, role, proven }) {
  const { spki, privateKey } = key();
  const start = await call(hub, "NodeEnrollmentService", "StartNodeEnrollment", {
    title,
    publicKey: spki.toString("base64"),
    metadata,
    clientNonce: randomBytes(32).toString("base64"),
    ...(role ? { role } : {}),
  });
  if (proven) {
    const hubKey = createHash("sha256").update(Buffer.from(start.hubPublicKey, "base64")).digest("hex");
    const signature = sign(privateKey, `trizano-node-enroll-v2\n${start.enrollment}\n${b64url(Buffer.from(start.challenge, "base64"))}\n${hubKey}`);
    await call(hub, "NodeEnrollmentService", "FinishNodeEnrollment", { enrollment: start.enrollment, signature: signature.toString("base64") });
  }
}

/** cleanup refuses every request that waits, as the signed-in owner (request). */
export async function cleanup(request, hub) {
  const { pairings = [] } = await call(hub, "DeviceService", "ListPairings", {}, request);
  for (const p of pairings) await call(hub, "DeviceService", "DecidePairing", { pairing: p.pairing, approve: false }, request);
  const { enrollments = [] } = await call(hub, "NodeService", "ListNodeEnrollments", {}, request);
  for (const e of enrollments) await call(hub, "NodeService", "DecideNodeEnrollment", { enrollment: e.enrollment, approve: false }, request);
}

const varint = (n) => {
  const out = [];
  for (; n > 127; n >>= 7) out.push((n & 127) | 128);
  return Buffer.from([...out, n]);
};
const field = (no, bytes) => Buffer.concat([varint((no << 3) | 2), varint(bytes.length), bytes]);

/**
 * entries makes the hub's roster, as far as the page can tell, the entries
 * given ({ name, title, origin }): the answer of DeviceService.ListEntries is
 * replaced, in JSON for the web client and in protobuf for the native one. Call
 * it before the page loads.
 */
export async function entries(page, list) {
  await page.route("**/*.DeviceService/ListEntries", (route) => {
    if ((route.request().headers()["content-type"] ?? "").includes("json")) {
      return route.fulfill({ contentType: "application/json", body: JSON.stringify({ entries: list }) });
    }
    const body = Buffer.concat(
      list.map((e) => field(1, Buffer.concat([field(1, Buffer.from(e.name)), field(2, Buffer.from(e.title)), field(3, Buffer.from(e.origin))]))),
    );
    return route.fulfill({ contentType: "application/proto", body });
  });
}

/**
 * proxy forwards what comes to a port of its own to the hub, streams included,
 * so that a page loaded from it can lose the hub at a moment of the scene's
 * choosing: cut ends the connections and refuses new ones, which is an outage
 * for the page. url is where to load the page from; close stops the proxy.
 */
export async function proxy(hub) {
  const { createServer, request } = await import("node:http");
  const target = new URL(hub);
  let cut = false;
  const server = createServer((req, res) => {
    if (cut) {
      req.socket.destroy();
      return;
    }
    const out = request(
      { host: target.hostname, port: target.port, method: req.method, path: req.url, headers: { ...req.headers, host: target.host, origin: hub } },
      (back) => {
        res.writeHead(back.statusCode, back.headers);
        back.pipe(res);
      },
    );
    out.on("error", () => res.destroy());
    res.on("close", () => out.destroy());
    req.pipe(out);
  });
  await new Promise((resolve) => server.listen(0, "localhost", resolve));
  return {
    url: `http://localhost:${server.address().port}`,
    cut: () => {
      cut = true;
      server.closeAllConnections();
    },
    close: () => server.close() && server.closeAllConnections(),
  };
}

const varint64 = (n) => {
  const out = [];
  for (let v = BigInt(n); ; v >>= 7n) {
    if (v < 128n) return Buffer.from([...out, Number(v)]);
    out.push(Number(v & 127n) | 128);
  }
};

/**
 * pb encodes a protobuf message from its fields, each [number, value]: a
 * string or a Buffer (a message pb made) goes length-delimited, a number, a
 * bigint or a boolean as a varint, and an array as that field repeated;
 * undefined is left out.
 */
export function pb(fields) {
  const one = (no, v) =>
    typeof v === "string" || Buffer.isBuffer(v)
      ? field(no, Buffer.from(v))
      : Buffer.concat([varint((no << 3) | 0), varint64(typeof v === "boolean" ? Number(v) : v)]);
  return Buffer.concat(fields.flatMap(([no, v]) => (v === undefined ? [] : (Array.isArray(v) ? v : [v]).map((x) => one(no, x)))));
}

/**
 * mock answers a unary RPC of the hub (as "NotifyService/ListChannels") in
 * its place: json to the web client, proto (a Buffer pb made) to the native
 * one. Call it before the page loads.
 */
export async function mock(page, method, json, proto) {
  await page.route(`**/*.${method}`, (route) =>
    (route.request().headers()["content-type"] ?? "").includes("json")
      ? route.fulfill({ contentType: "application/json", body: JSON.stringify(json) })
      : route.fulfill({ contentType: "application/proto", body: proto }),
  );
}
