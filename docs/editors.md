# Editors and Git clients

Your editor may show the private notes as a second repository. This is how to hide it.

## VS Code

The `.incognito/` folder is a worktree of the private store, so it has its own `.git` file.

VS Code lists `.incognito/` as a second repository next to the public one. It shows the notes branch (for example `proj/app`) and its untracked or changed notes. You can commit and push the notes from the same window.

This was checked in the Source Control view of a recent VS Code on macOS with built-in extensions only. Other versions and platforms may differ.

To hide the notes repo, add this to your user or workspace settings:

```json
{
  "git.repositoryScanIgnoredFolders": [".incognito"]
}
```

With the setting on, the Source Control view shows only the public repo. The notes stay in the Explorer. To keep the second repository, do nothing. `git incognito sync` does the same job from the terminal.

## Other clients

Any client that scans for nested repos can show `.incognito/` the same way. A client that only reads the top-level `.git` sees one repo.
