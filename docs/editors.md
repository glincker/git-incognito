# Editors and Git clients

Your editor may show the private notes as a second repository. This is how to hide it.

## VS Code

The public repo keeps its normal Source Control view. The `.incognito/` folder is a worktree of the private store, so it has its own `.git` file.

VS Code scans one folder level down for nested repositories (`git.repositoryScanMaxDepth`, default 1). It can list `.incognito/` as a second repository. It also lists worktrees when `git.detectWorktrees` is on.

This follows the VS Code docs. It is not yet confirmed in the UI.

To hide the notes repo, add this to your user or workspace settings:

```json
{
  "git.repositoryScanIgnoredFolders": [".incognito"]
}
```

To keep it, do nothing. You can then commit and push the notes from the same window. `git incognito sync` does the same thing.

## Other clients

Any client that scans for nested repos can show `.incognito/` the same way. A client that only reads the top-level `.git` sees one repo.
