#!/usr/bin/env node
// Assembles the npm packages from GoReleaser archives. No dependencies.
// Usage: node scripts/build-npm.mjs --version 0.2.0 [--dist dist] [--out dist/npm] [--dry-run]
import { execFileSync } from "node:child_process";
import { cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync, chmodSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");

const TARGETS = [
  { goos: "darwin", goarch: "amd64", os: "darwin", cpu: "x64" },
  { goos: "darwin", goarch: "arm64", os: "darwin", cpu: "arm64" },
  { goos: "linux", goarch: "amd64", os: "linux", cpu: "x64" },
  { goos: "linux", goarch: "arm64", os: "linux", cpu: "arm64" },
  { goos: "windows", goarch: "amd64", os: "win32", cpu: "x64" },
  { goos: "windows", goarch: "arm64", os: "win32", cpu: "arm64" },
];
// Platform packages to leave out (space or comma separated), e.g. while a name is not registered yet.
const SKIP = new Set((process.env.NPM_SKIP_PLATFORMS || "").split(/[\s,]+/).filter(Boolean));
const BINARIES = ["git-incognito", "git-incognitor"];

function parseArgs(argv) {
  const opts = { dist: "dist", out: "", version: "", dryRun: false };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--dry-run") opts.dryRun = true;
    else if (a === "--dist") opts.dist = argv[++i];
    else if (a === "--out") opts.out = argv[++i];
    else if (a === "--version") opts.version = argv[++i];
    else throw new Error(`unknown argument ${a}`);
  }
  opts.version = (opts.version || "").replace(/^v/, "");
  if (!/^\d+\.\d+\.\d+([-+][0-9A-Za-z.+-]+)?$/.test(opts.version)) {
    throw new Error("--version X.Y.Z is required");
  }
  opts.dist = resolve(opts.dist);
  opts.out = resolve(opts.out || join(opts.dist, "npm"));
  return opts;
}

function extract(archive, dest) {
  mkdirSync(dest, { recursive: true });
  if (archive.endsWith(".zip")) execFileSync("unzip", ["-q", "-o", archive, "-d", dest]);
  else execFileSync("tar", ["-xzf", archive, "-C", dest]);
}

function writeJson(file, data) {
  writeFileSync(file, `${JSON.stringify(data, null, 2)}\n`);
}

// npm refused the name git-incognito-win32-x64 (spam filter), so that one package is named "windows".
// The launcher maps process.platform to the package name, so users never see the difference.
function platformName(t) {
  if (t.os === "win32" && t.cpu === "x64") return "git-incognito-windows-x64";
  return `git-incognito-${t.os}-${t.cpu}`;
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  const mainTemplate = join(root, "npm", "main");
  const base = JSON.parse(readFileSync(join(mainTemplate, "package.json"), "utf8"));
  rmSync(opts.out, { recursive: true, force: true });
  mkdirSync(opts.out, { recursive: true });
  const scratch = mkdtempSync(join(tmpdir(), "gi-npm-"));
  const dirs = [];

  try {
    for (const t of TARGETS) {
      if (SKIP.has(platformName(t))) {
        console.log(`skipping ${platformName(t)} (NPM_SKIP_PLATFORMS)`);
        continue;
      }
      const ext = t.goos === "windows" ? "zip" : "tar.gz";
      const archive = join(opts.dist, `git-incognito_${opts.version}_${t.goos}_${t.goarch}.${ext}`);
      if (!existsSync(archive)) throw new Error(`missing archive ${archive}`);
      const unpacked = join(scratch, `${t.goos}-${t.goarch}`);
      extract(archive, unpacked);

      const name = platformName(t);
      const dir = join(opts.out, name);
      mkdirSync(join(dir, "bin"), { recursive: true });
      for (const bin of BINARIES) {
        const file = t.goos === "windows" ? `${bin}.exe` : bin;
        const src = join(unpacked, file);
        if (!existsSync(src)) throw new Error(`${file} not found in ${archive}`);
        cpSync(src, join(dir, "bin", file));
        if (t.goos !== "windows") chmodSync(join(dir, "bin", file), 0o755);
      }
      cpSync(join(root, "LICENSE"), join(dir, "LICENSE"));
      writeJson(join(dir, "package.json"), {
        name,
        version: opts.version,
        description: `git-incognito prebuilt binary for ${t.os} ${t.cpu}`,
        license: base.license,
        homepage: base.homepage,
        bugs: base.bugs,
        repository: base.repository,
        os: [t.os],
        cpu: [t.cpu],
        files: ["bin", "LICENSE"],
        engines: base.engines,
      });
      dirs.push(dir);
    }

    const mainDir = join(opts.out, "git-incognito");
    cpSync(mainTemplate, mainDir, { recursive: true });
    cpSync(join(root, "LICENSE"), join(mainDir, "LICENSE"));
    const optional = {};
    for (const t of TARGETS) if (!SKIP.has(platformName(t))) optional[platformName(t)] = opts.version;
    writeJson(join(mainDir, "package.json"), { ...base, version: opts.version, optionalDependencies: optional });
    dirs.push(mainDir);
  } finally {
    rmSync(scratch, { recursive: true, force: true });
  }

  console.log(`assembled ${dirs.length} packages in ${opts.out}`);
  for (const dir of dirs) {
    if (opts.dryRun) {
      const out = execFileSync("npm", ["pack", "--dry-run", "--json", "--ignore-scripts"], { cwd: dir, encoding: "utf8" });
      const info = JSON.parse(out)[0];
      console.log(`${info.name}@${info.version}: ${info.files.length} files, packed ${info.size} bytes, unpacked ${info.unpackedSize} bytes`);
    } else {
      console.log(dir);
    }
  }
}

try {
  main();
} catch (err) {
  console.error(`build-npm: ${err.message}`);
  process.exit(1);
}
