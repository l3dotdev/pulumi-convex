import { createHash } from "node:crypto";

export const pulumiVersion = "3.272.0";
// Reviewed upstream pulumi-3.272.0-checksums.txt; never resolve "latest".
const checksums = {
  "darwin-arm64":
    "1fb554bf39ad83ba6eef6ecb7ac5a14b8158941ccd97d201837d13dc09806014",
  "darwin-x64":
    "2c11154168e4dc58d43c2b70b0941fa3335d911af2806feac7bf3b8072a5f09a",
  "linux-arm64":
    "4f0741901b8982c4326b702dabf483c63d2cf77c88ac42dd752b72541284a534",
  "linux-x64":
    "58d545f2b98761051922008ebd381ecef95484d7f7a5ff7faa15d7a780ea84f6",
  "windows-x64":
    "cb0826d18d5b8b17a5faa9c818c24fc98c42adb475aed85d2ea5f3bd5f56769c",
};

/** @param {string} platform @param {string} architecture */
export function pulumiArchive(platform, architecture) {
  const os = platform === "win32" ? "windows" : platform;
  const key = `${os}-${architecture}`;
  const checksum = checksums[/** @type {keyof typeof checksums} */ (key)];
  if (!checksum) throw new Error("Unsupported native Pulumi CI target");
  const file = `pulumi-v${pulumiVersion}-${key}.${os === "windows" ? "zip" : "tar.gz"}`;
  return {
    file,
    checksum,
    url: `https://github.com/pulumi/pulumi/releases/download/v${pulumiVersion}/${file}`,
  };
}

/** @param {Buffer} bytes @param {string} expected */
export function verifyPulumiDigest(bytes, expected) {
  if (
    !/^[a-f0-9]{64}$/.test(expected) ||
    createHash("sha256").update(bytes).digest("hex") !== expected
  ) {
    throw new Error("Pinned Pulumi CLI archive checksum mismatch");
  }
}

/** Reject wrong-machine files even where Rosetta/emulation would run them.
 * @param {Buffer} header @param {string} platform @param {string} architecture */
export function verifyPulumiMachine(header, platform, architecture) {
  pulumiArchive(platform, architecture);
  let machine;
  let expected;
  if (
    platform === "linux" &&
    header.length >= 20 &&
    header.subarray(0, 4).equals(Buffer.from([127, 69, 76, 70])) &&
    header[4] === 2 &&
    header[5] === 1
  ) {
    machine = header.readUInt16LE(18);
    expected = architecture === "arm64" ? 183 : 62;
  } else if (
    platform === "darwin" &&
    header.length >= 8 &&
    header.readUInt32LE(0) === 0xfeedfacf
  ) {
    machine = header.readUInt32LE(4);
    expected = architecture === "arm64" ? 0x0100000c : 0x01000007;
  } else if (
    platform === "win32" &&
    header.length >= 64 &&
    header.subarray(0, 2).toString() === "MZ"
  ) {
    const offset = header.readUInt32LE(60);
    if (
      offset + 6 <= header.length &&
      header.readUInt32LE(offset) === 0x00004550
    )
      machine = header.readUInt16LE(offset + 4);
    expected = 0x8664;
  }
  if (machine === undefined || machine !== expected)
    throw new Error(
      "Pulumi CLI binary format/architecture differs from its native runner",
    );
}
