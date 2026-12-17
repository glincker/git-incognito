<p align="center"><a href="https://github.com/glincker/git-incognito"><img src="https://raw.githubusercontent.com/glincker/git-incognito/main/assets/brand/lockup-on-light.svg" alt="git-incognito" width="340"></a></p>

<p align="center"><a href="https://github.com/glincker/git-incognito"><img src="https://raw.githubusercontent.com/glincker/git-incognito/main/docs/assets/social-preview.jpg" alt="git-incognito: private notes that never reach your public repo. Four agent files locked on a public repo card, and a push rejected layer under it." width="860"></a></p>

Keep private notes, agent rules and plans beside a public repo without leaking them.

```sh
npm i -g git-incognito
git-incognito version
```

This package ships the prebuilt Go binary through per-platform packages, so Go is not needed and no install script runs.
The old name `git-incognitor` stays available as an alias.

Docs and source: https://github.com/glincker/git-incognito

## Use it from Node (experimental)

```js
const { check, scan, run, binaryPath } = require("git-incognito");

const report = check({ text: "Release notes", kind: "pr-body" }); // or { staged: true } or { range: "a..b" }
if (!report.ok) process.exit(1);

const secrets = scan(["docs/agents.md"]);
```

`run(args, opts)` returns `{ code, stdout, stderr }` and never throws for a non-zero exit. `check` and `scan` call the binary with `--json` and return the parsed report. A leak is a report with `ok: false`, not an exception. Types ship in `index.d.ts`. Set `GITINCOGNITO_BIN` to use another binary. See [docs/sdk.md](https://github.com/glincker/git-incognito/blob/main/docs/sdk.md).
