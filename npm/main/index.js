"use strict";
// Small programmatic API over the git-incognito binary. Stable surface, see docs/sdk.md. No dependencies; every call runs the binary with --json.
const { spawnSync } = require("node:child_process");
const { locate, BinaryError } = require("./lib/run.js");

/** The engine reported a failure. `code` is its exit code. */
class CommandError extends Error {
  constructor(message, code) {
    super(message);
    this.name = "CommandError";
    this.code = code;
  }
}

/** Absolute path of the binary that will run. Throws if there is none. */
function binaryPath() {
  return locate("git-incognito");
}

/**
 * Run the binary once and wait. Never throws for a non-zero exit.
 * @param {string[]} args
 * @param {{cwd?: string, env?: NodeJS.ProcessEnv, input?: string, timeout?: number}} [opts]
 * @returns {{code: number, stdout: string, stderr: string}}
 */
function run(args, opts = {}) {
  if (!Array.isArray(args) || args.some((a) => typeof a !== "string")) {
    throw new TypeError("args must be an array of strings");
  }
  const res = spawnSync(binaryPath(), args, {
    cwd: opts.cwd,
    env: opts.env ? { ...process.env, ...opts.env } : process.env,
    input: opts.input,
    timeout: opts.timeout,
    encoding: "utf8",
    maxBuffer: 64 * 1024 * 1024,
  });
  if (res.error) throw new Error(`cannot run git-incognito: ${res.error.message}`);
  return { code: res.status === null ? 1 : res.status, stdout: res.stdout, stderr: res.stderr };
}

/** Run with --json and parse stdout. Exit 0 and 2 carry a report; others throw. */
function json(args, opts) {
  const r = run([...args, "--json"], opts);
  let doc;
  try {
    doc = JSON.parse(r.stdout);
  } catch {
    throw new Error(`git-incognito ${args.join(" ")} exited ${r.code} without JSON: ${r.stderr.trim()}`);
  }
  if (r.code !== 0 && r.code !== 2) {
    throw new CommandError(doc && doc.error ? doc.error : `git-incognito exited ${r.code}`, r.code);
  }
  return doc;
}

/**
 * Leak guard. With no option it checks the staged changes.
 * @param {{staged?: boolean, range?: string, text?: string, kind?: string, cwd?: string}} [opts]
 */
function check(opts = {}) {
  const base = { cwd: opts.cwd };
  if (typeof opts.text === "string") {
    return json(["guard", "check", "--stdin", "--kind", opts.kind || "text"], { ...base, input: opts.text });
  }
  if (opts.range) return json(["guard", "check", "--range", opts.range], base);
  return json(["guard", "check", "--staged"], base);
}

/**
 * Secret scan of agent config files, plus any extra paths.
 * @param {string[]} [paths] relative to the project root
 * @param {{cwd?: string, staged?: boolean, history?: boolean}} [opts]
 */
function scan(paths = [], opts = {}) {
  const args = ["guard", "scan"];
  if (opts.staged) args.push("--staged");
  if (opts.history) args.push("--history");
  if (paths.length > 0) args.push("--paths", paths.join(","));
  return json(args, { cwd: opts.cwd });
}

module.exports = { binaryPath, run, check, scan, BinaryError, CommandError };
