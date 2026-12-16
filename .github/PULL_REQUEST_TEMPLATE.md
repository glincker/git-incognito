## What and why

<!-- What changes, and the problem it solves. Link an issue if there is one. -->

## How tested

<!-- Commands you ran, for example `go vet ./... && go test ./...`. -->

## Checklist

- [ ] The PR title follows Conventional Commits (`feat`, `fix`, `perf`, `refactor`, `docs`, `test`, `chore`)
- [ ] `go vet ./... && go test ./...` passes
- [ ] Tests use temp dirs and local bare remotes only, no network
- [ ] No tracked project file is written by the tool
- [ ] No force push and no branch deletion is introduced
- [ ] No private paths, hostnames, names or secrets in code, tests, docs or the PR text
- [ ] Docs updated if behavior or flags changed
