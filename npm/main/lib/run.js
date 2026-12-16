"use strict";
// Finds the prebuilt binary from the matching platform package and runs it.
const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");

const PLATFORMS = {
  "darwin-arm64": "git-incognito-darwin-arm64",
  "darwin-x64": "git-incognito-darwin-x64",
  "linux-arm64": "git-incognito-linux-arm64",
  "linux-x64": "git-incognito-linux-x64",
  "win32-arm64": "git-incognito-win32-arm64",
  "win32-x64": "git-incognito-windows-x64",
};

class BinaryError extends Error {}

function fail(message) {
  process.stderr.write(`git-incognito: ${message}\n`);
  process.exit(1);
}

function bad(message) {
  throw new BinaryError(message);
}

// GITINCOGNITO_BIN points at a binary to use instead of the platform package
// (for tests, local builds and unsupported platforms).
function locate(binary) {
  const override = process.env.GITINCOGNITO_BIN;
  if (override) {
    if (!fs.existsSync(override)) bad(`GITINCOGNITO_BIN does not exist: ${override}`);
    return override;
  }
  const key = `${process.platform}-${process.arch}`;
  const pkg = PLATFORMS[key];
  if (!pkg) {
    bad(
      `no prebuilt binary for ${key}. Supported: ${Object.keys(PLATFORMS).join(", ")}. ` +
        "Download a release or build from source: https://github.com/glincker/git-incognito"
    );
  }
  let root;
  try {
    root = path.dirname(require.resolve(`${pkg}/package.json`));
  } catch {
    bad(
      `the platform package ${pkg} is missing. Reinstall without --omit=optional, ` +
        "or run npm install again with optional dependencies enabled."
    );
  }
  const file = path.join(root, "bin", process.platform === "win32" ? `${binary}.exe` : binary);
  if (!fs.existsSync(file)) bad(`binary not found at ${file}`);
  if (process.platform !== "win32") {
    try {
      fs.accessSync(file, fs.constants.X_OK);
    } catch {
      try {
        fs.chmodSync(file, 0o755);
      } catch {
        bad(`cannot make ${file} executable`);
      }
    }
  }
  return file;
}

function run(binary) {
  let file;
  try {
    file = locate(binary);
  } catch (err) {
    if (err instanceof BinaryError) fail(err.message);
    throw err;
  }
  const result = spawnSync(file, process.argv.slice(2), { stdio: "inherit" });
  if (result.error) fail(`cannot run ${file}: ${result.error.message}`);
  if (result.signal) {
    process.kill(process.pid, result.signal);
    return;
  }
  process.exit(result.status === null ? 1 : result.status);
}

module.exports = { run, locate, BinaryError, PLATFORMS };
