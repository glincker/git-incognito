"use strict";
const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");

// A fake binary: prints canned JSON chosen by the arguments, exits like the real one.
function fakeBinary(dir) {
  const file = path.join(dir, "fake-incognito.js");
  fs.writeFileSync(
    file,
    `#!/usr/bin/env node
const a = process.argv.slice(2);
const say = (o, code) => { process.stdout.write(JSON.stringify(o)); process.exit(code); };
if (a.includes("boom")) say({ ok: false, error: "boom", code: 1 }, 1);
if (a[0] === "echo") { process.stdout.write(a.slice(1).join(" ")); process.stderr.write("err"); process.exit(7); }
if (a[0] === "guard" && a[1] === "check" && a.includes("--stdin")) {
  let t = ""; process.stdin.on("data", (d) => (t += d)).on("end", () => {
    if (t.includes("leak")) say({ schema: 1, ok: false, mode: "stdin", index: "fresh", findings: [{ kind: "block-word", detail: "x" }] }, 2);
    say({ schema: 1, ok: true, mode: "stdin", index: "fresh", findings: [] }, 0);
  });
} else if (a[0] === "guard" && a[1] === "check") {
  say({ schema: 1, ok: true, mode: a.includes("--range") ? "range" : "staged", index: "none", findings: [] }, 0);
} else if (a[0] === "guard" && a[1] === "scan") {
  say({ schema: 1, ok: true, mode: "agent-files", findings: [], files_scanned: a.includes("--paths") ? 9 : 1 }, 0);
} else { say({ ok: false, error: "boom", code: 1 }, 1); }
`,
    { mode: 0o755 }
  );
  return file;
}

const dir = fs.mkdtempSync(path.join(os.tmpdir(), "gi-node-"));
process.env.GITINCOGNITO_BIN = fakeBinary(dir);
const api = require("../index.js");

test("binaryPath honors GITINCOGNITO_BIN", () => {
  assert.equal(api.binaryPath(), process.env.GITINCOGNITO_BIN);
});

test("run returns code, stdout and stderr without throwing", () => {
  assert.deepEqual(api.run(["echo", "a", "b"]), { code: 7, stdout: "a b", stderr: "err" });
  assert.throws(() => api.run("nope"), TypeError);
});

test("check reads staged, range and text modes", () => {
  assert.equal(api.check().mode, "staged");
  assert.equal(api.check({ range: "a..b" }).mode, "range");
  assert.equal(api.check({ text: "fine" }).ok, true);
});

test("check returns a leak report instead of throwing (exit 2)", () => {
  const r = api.check({ text: "a leak" });
  assert.equal(r.ok, false);
  assert.equal(r.findings[0].kind, "block-word");
});

test("scan passes paths and parses the report", () => {
  assert.equal(api.scan().files_scanned, 1);
  assert.equal(api.scan(["a.md", "b.md"]).files_scanned, 9);
});

test("a real failure throws with the engine message and code", () => {
  assert.throws(() => api.check({ range: "boom" }), (err) => err.message === "boom" && err.code === 1);
});

test("a missing override fails with a clear error", () => {
  const keep = process.env.GITINCOGNITO_BIN;
  process.env.GITINCOGNITO_BIN = path.join(dir, "missing");
  try {
    assert.throws(() => api.binaryPath(), /GITINCOGNITO_BIN does not exist/);
  } finally {
    process.env.GITINCOGNITO_BIN = keep;
  }
});

test("engine failures throw CommandError with code", () => {
  assert.throws(() => api.check({ range: "boom" }), (err) => err instanceof api.CommandError && err.code === 1);
});

// The types must declare every field the Go package serializes for the same reports.
test("index.d.ts declares every JSON field of the Go reports", () => {
  const goFile = path.join(__dirname, "..", "..", "..", "pkg", "incognito", "incognito.go");
  if (!fs.existsSync(goFile)) return;
  const go = fs.readFileSync(goFile, "utf8");
  const dts = fs.readFileSync(path.join(__dirname, "..", "index.d.ts"), "utf8");
  const pairs = [["Finding", "Finding"], ["CheckReport", "CheckReport"], ["ScanFinding", "ScanFinding"], ["ScanReport", "ScanReport"]];
  for (const [goName, tsName] of pairs) {
    const gm = go.match(new RegExp(`type ${goName} struct \\{([\\s\\S]*?)\\n\\}`));
    const tm = dts.match(new RegExp(`export interface ${tsName} \\{([\\s\\S]*?)\\n\\}`));
    assert.ok(gm && tm, `${goName} not found`);
    const tags = [...gm[1].matchAll(/`json:"([a-z_]+)/g)].map((m) => m[1]);
    assert.ok(tags.length > 0);
    for (const tag of tags) {
      assert.match(tm[1], new RegExp(`\\b${tag}\\??:`), `${tsName}.${tag} missing in index.d.ts`);
    }
  }
});

test("fake report fields are all typed", () => {
  const dts = fs.readFileSync(path.join(__dirname, "..", "index.d.ts"), "utf8");
  const tm = dts.match(/export interface CheckReport \{([\s\S]*?)\n\}/)[1];
  for (const key of Object.keys(api.check({ text: "fine" }))) {
    assert.match(tm, new RegExp(`\\b${key}\\??:`), key);
  }
});
