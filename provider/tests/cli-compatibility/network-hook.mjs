// Test-process-only HTTP routing. Production never loads this module.
import net from "node:net";

const fixture = new URL(process.env.CONVEX_CLI_FIXTURE_ENDPOINT ?? "");
if (fixture.hostname !== "127.0.0.1" || fixture.protocol !== "http:") {
  throw new Error(
    "CLI compatibility hook requires an explicit loopback fixture",
  );
}
const fetchNative = globalThis.fetch;
const connectNative = net.Socket.prototype.connect;
net.Socket.prototype.connect = function (...args) {
  const first = Array.isArray(args[0]) ? args[0][0] : args[0];
  const options =
    typeof first === "object" && first !== null
      ? first
      : {
          port: first,
          host: typeof args[1] === "string" ? args[1] : "localhost",
        };
  const host = options.host ?? options.hostname;
  if (host !== "127.0.0.1" || String(options.port) !== fixture.port) {
    throw new Error("Unexpected non-fixture socket in CLI compatibility test");
  }
  return connectNative.apply(this, args);
};
globalThis.fetch = async (input, init) => {
  const request = new Request(input, init);
  const original = new URL(request.url);
  const redirected = new URL(original.pathname + original.search, fixture);
  const headers = new Headers(request.headers);
  headers.set("X-Fixture-Original-Host", original.hostname);
  const body =
    request.method === "GET" || request.method === "HEAD"
      ? undefined
      : await request.arrayBuffer();
  return fetchNative(redirected, {
    method: request.method,
    headers,
    ...(body === undefined ? {} : { body }),
    signal: request.signal,
  });
};
