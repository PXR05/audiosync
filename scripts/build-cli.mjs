import { mkdirSync } from "node:fs";
import { spawnSync } from "node:child_process";
import config from "../mygo.config.ts";

const name = config.name ?? "AudioSync";
const identifier = config.identifier ?? "com.audiosync.app";
const version = config.version ?? "0.2.4";
const targets = ["amd64", "arm64"];

for (const arch of targets) {
  const outDir = `resources/windows-${arch}`;
  const outFile = `${outDir}/AudioSync.com`;
  mkdirSync(outDir, { recursive: true });

  const flags = [
    "-s",
    "-w",
    `-X "github.com/egoist/mygo.production=1"`,
    `-X "github.com/egoist/mygo.packageName=${name}"`,
    `-X "github.com/egoist/mygo.packageVersion=${version}"`,
    `-X "github.com/egoist/mygo.packageIdentifier=${identifier}"`,
    `-X "cymatic-sync/internal/updater.BuildVersion=${version}"`,
  ];

  if (config.updates?.publicKey) {
    let feed = "";
    if (config.updates.github) {
      feed = `https://github.com/${config.updates.github}/releases/latest/download/update-windows-${arch}.json`;
    } else if (config.updates.url) {
      feed = `${config.updates.url.replace(/\/+$/, "")}/update-windows-${arch}.json`;
    }
    if (feed) {
      flags.push(`-X "github.com/egoist/mygo.packageUpdateFeed=${feed}"`);
      flags.push(`-X "github.com/egoist/mygo.packageUpdateKey=${config.updates.publicKey}"`);
    }
  }

  const res = spawnSync(
    "go",
    ["build", "-trimpath", "-ldflags", flags.join(" "), "-o", outFile, "./cmd/audiosync"],
    {
      stdio: "inherit",
      env: {
        ...process.env,
        CGO_ENABLED: "0",
        GOOS: "windows",
        GOARCH: arch,
      },
    }
  );
  if (res.status !== 0) {
    process.exit(res.status ?? 1);
  }
}
