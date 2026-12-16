# Browser playground

The site in `site/` has a leak check you can try without installing anything. It runs the same chunker and matcher as `git incognito guard check`, compiled to WebAssembly. Both textareas stay in the page. Nothing is uploaded and the page has no analytics or third-party scripts.

## What it does

1. You paste a private note.
2. You paste the text you are about to send.
3. The page fingerprints the note in memory, checks the text, and reports match or no match. On a match it lists the lines of the text that sit next to a matching chunk.

Real run from Node with the same wasm file, using the default demo text:

```
{"match":true,"detail":"2 of 6 chunks match private notes","lines":[2,3,4],"chunks":7}
```

An unrelated text returns `"match":false`.

## Limits

- It needs a note of a few sentences. Chunks average 256 bytes, so a very short note is not fingerprinted and a short excerpt of a short note may not match.
- Line numbers are a locator. The verdict comes from the chunk count, the lines come from checking windows of three lines.
- Only the content rules run: chunk fingerprints. Paths, block words and the secret scan need a project and are CLI only.
- Notes and text are capped at 512 KB each.
- The index is unkeyed here because nothing is stored.

## Build

```sh
sh scripts/build-site.sh
python3 -m http.server -d site 8000
```

The script builds `cmd/gitincognito-wasm` with `GOOS=js GOARCH=wasm` and copies `wasm_exec.js` from the Go toolchain into `site/`. Both outputs are gitignored. The wasm file is about 4 MB, about 1.1 MB gzipped. The normal build and tests are unaffected: the entry point has a `js && wasm` build tag, and `internal/fsx/stub_js.go` only compiles for `js`.

## Deploy

`.github/workflows/pages.yml` builds the site and deploys it with `actions/deploy-pages` on pushes to `main` that touch the site or the guard code. The repository owner must enable Pages first: Settings, Pages, Source set to GitHub Actions.
