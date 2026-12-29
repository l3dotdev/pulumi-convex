import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import test from "node:test";
import {
  pulumiArchive,
  pulumiVersion,
  verifyPulumiDigest,
  verifyPulumiMachine,
} from "./pulumi-cli-policy.mjs";

test("Pulumi CI installer selects pinned native archives, not x64 for every runner", () => {
  for (const os of ["linux", "darwin"])
    for (const arch of ["x64", "arm64"]) {
      const archive = pulumiArchive(os, arch);
      assert.equal(
        archive.file,
        `pulumi-v${pulumiVersion}-${os}-${arch}.tar.gz`,
      );
      assert.match(archive.checksum, /^[a-f0-9]{64}$/);
    }
  assert.match(pulumiArchive("win32", "x64").file, /windows-x64\.zip$/);
  for (const pair of [
    ["linux", "ia32"],
    ["win32", "arm64"],
    ["freebsd", "x64"],
  ])
    assert.throws(() => pulumiArchive(pair[0] ?? "", pair[1] ?? ""));
  const bytes = Buffer.from("owned test archive");
  verifyPulumiDigest(bytes, createHash("sha256").update(bytes).digest("hex"));
  assert.throws(() => verifyPulumiDigest(bytes, "0".repeat(64)), /checksum/);
});
test("native machine checks reject x64 binaries labeled ARM64 even under emulation", () => {
  const elf = Buffer.alloc(64);
  Buffer.from([127, 69, 76, 70]).copy(elf);
  elf[4] = 2;
  elf[5] = 1;
  elf.writeUInt16LE(183, 18);
  verifyPulumiMachine(elf, "linux", "arm64");
  assert.throws(() => verifyPulumiMachine(elf, "linux", "x64"), /architecture/);
  elf.writeUInt16LE(62, 18);
  verifyPulumiMachine(elf, "linux", "x64");
  const macho = Buffer.alloc(64);
  macho.writeUInt32LE(0xfeedfacf, 0);
  macho.writeUInt32LE(0x0100000c, 4);
  verifyPulumiMachine(macho, "darwin", "arm64");
  assert.throws(
    () => verifyPulumiMachine(macho, "darwin", "x64"),
    /architecture/,
  );
  macho.writeUInt32LE(0x01000007, 4);
  verifyPulumiMachine(macho, "darwin", "x64");
  const pe = Buffer.alloc(256);
  pe.write("MZ");
  pe.writeUInt32LE(128, 60);
  pe.writeUInt32LE(0x00004550, 128);
  pe.writeUInt16LE(0x8664, 132);
  verifyPulumiMachine(pe, "win32", "x64");
  pe.writeUInt16LE(0xaa64, 132);
  assert.throws(() => verifyPulumiMachine(pe, "win32", "x64"), /architecture/);
  assert.throws(
    () => verifyPulumiMachine(Buffer.alloc(0), "linux", "arm64"),
    /architecture/,
  );
});
