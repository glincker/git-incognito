# Security policy

## Reporting a vulnerability

Report vulnerabilities privately through GitHub private vulnerability reporting:
open the repository's Security tab and choose "Report a vulnerability". Please do not
open a public issue, discussion or pull request for a suspected vulnerability.

Include the version (`git incognito version`), your OS and git version, and steps to
reproduce. Redact private paths and remote URLs.

## Scope

In scope: the `git-incognito` binary, the pre-push leak guard, hooks, adapters, the MCP
server, the installer (`install.sh`) and the release pipeline. Examples: a way to make the
guard miss private content, a write to a tracked project file, a force push, following a
symlink out of the project, or a tampered release artifact.

Out of scope: problems that need an already compromised machine, and issues in third party
tools that this project only calls (report those upstream).

## Supported versions

The project is at v0.x. Only the latest released version receives fixes. Upgrade with
`git incognito upgrade` before reporting.

## What to expect

This is a volunteer maintained project. Reports are read and acknowledged on a best effort
basis, with no guaranteed response time. Valid reports are fixed in a patch release and
credited in the advisory unless you prefer otherwise. Please give the maintainers a
reasonable chance to release a fix before disclosing details.
