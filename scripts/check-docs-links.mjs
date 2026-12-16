// Checks internal links and anchors in README.md and docs/**/*.md. No network.
import { readFileSync, readdirSync, existsSync, statSync } from "node:fs";
import { dirname, join, resolve, relative } from "node:path";

const root = resolve(process.argv[2] || ".");
const files = [join(root, "README.md")];
const walk = (dir) => {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p);
    else if (name.endsWith(".md")) files.push(p);
  }
};
walk(join(root, "docs"));

const slug = (h) =>
  h
    .trim()
    .toLowerCase()
    .replace(/`/g, "")
    .replace(/[^\p{L}\p{N}\s_-]/gu, "")
    .replace(/\s/g, "-");

const anchorCache = new Map();
const anchors = (file) => {
  if (!anchorCache.has(file)) {
    const set = new Set();
    let fence = false;
    for (const line of readFileSync(file, "utf8").split("\n")) {
      if (/^\s*```/.test(line)) fence = !fence;
      const m = !fence && line.match(/^#{1,6}\s+(.*?)\s*#*$/);
      if (m) set.add(slug(m[1].replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")));
    }
    anchorCache.set(file, set);
  }
  return anchorCache.get(file);
};

let bad = 0;
const fail = (file, msg) => {
  console.error(`${relative(root, file)}: ${msg}`);
  bad++;
};

for (const file of files) {
  let fence = false;
  const lines = readFileSync(file, "utf8").split("\n");
  for (const line of lines) {
    if (/^\s*```/.test(line)) fence = !fence;
    if (fence) continue;
    const text = line.replace(/`[^`]*`/g, "");
    for (const m of text.matchAll(/\]\(([^)\s]+)(?:\s+"[^"]*")?\)/g)) {
      const target = m[1];
      if (/^[a-z][a-z0-9+.-]*:/i.test(target) || target.startsWith("//")) continue;
      const [pathPart, frag] = target.split("#");
      const dest = pathPart ? resolve(dirname(file), pathPart) : file;
      if (!existsSync(dest)) {
        fail(file, `missing file: ${target}`);
        continue;
      }
      if (frag && dest.endsWith(".md") && !statSync(dest).isDirectory()) {
        if (!anchors(dest).has(frag.toLowerCase())) fail(file, `missing anchor: ${target}`);
      }
    }
  }
}
if (bad) {
  console.error(`${bad} broken link(s)`);
  process.exit(1);
}
console.log(`docs links ok (${files.length} files)`);
