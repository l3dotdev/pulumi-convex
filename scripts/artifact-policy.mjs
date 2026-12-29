import { gzipSync } from "node:zlib";

export const supportedTargets = [
  "windows-amd64",
  "linux-amd64",
  "linux-arm64",
  "darwin-amd64",
  "darwin-arm64",
];

/** @param {string | undefined} value */
export function selectTargets(value) {
  const selected = value === undefined ? supportedTargets : value.split(",");
  if (
    !selected.length ||
    selected.some((target) => !supportedTargets.includes(target)) ||
    new Set(selected).size !== selected.length
  ) {
    throw new Error(
      "CONVEX_BUILD_TARGETS must be a nonempty comma-separated subset of the five supported targets without duplicates",
    );
  }
  return selected;
}

/** Deterministic single-file ustar/gzip for our own native executable.
 * @param {string} name @param {Buffer} bytes */
export function archiveBinary(name, bytes) {
  if (!/^pulumi-resource-convex(?:\.exe)?$/.test(name) || bytes.length === 0) {
    throw new Error("Archive requires one nonempty provider executable");
  }
  const header = Buffer.alloc(512);
  /** @param {string} value @param {number} offset @param {number} length */
  const field = (value, offset, length) => {
    header.write(value, offset, length, "ascii");
  };
  field(name, 0, 100);
  field("0000755\0", 100, 8);
  field("0000000\0", 108, 8);
  field("0000000\0", 116, 8);
  field(bytes.length.toString(8).padStart(11, "0") + "\0", 124, 12);
  field("00000000000\0", 136, 12); // Fixed candidate mtime; no host timestamps.
  header.fill(32, 148, 156);
  field("0", 156, 1);
  field("ustar\0", 257, 6);
  field("00", 263, 2);
  const checksum = header.reduce((sum, value) => sum + value, 0);
  field(checksum.toString(8).padStart(6, "0") + "\0 ", 148, 8);
  return gzipSync(
    Buffer.concat([
      header,
      bytes,
      Buffer.alloc(((512 - (bytes.length % 512)) % 512) + 1024),
    ]),
    { level: 9 },
  );
}
