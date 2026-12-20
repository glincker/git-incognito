# Editors and Git clients

Your editor may show the private notes as a second repository. This is how to hide it.

## VS Code

The `.incognito/` folder is a worktree of the private store, so it has its own `.git` file.

VS Code lists `.incognito/` as a second repository next to the public one. It shows the notes branch (for example `proj/app`) and its untracked or changed notes. You can commit and push the notes from the same window.

This was checked in the Source Control view of a recent VS Code on macOS with built-in extensions only. Other versions and platforms may differ.

The quick way is one command. It prints a plan first and writes only with `--apply`:

```sh
git incognito editor vscode            # show the plan for .vscode/settings.json
git incognito editor vscode --apply    # write it
git incognito editor vscode --user --apply
```

- `--workspace` (the default) edits `.vscode/settings.json` in the project. If git tracks that file, the command stops with exit code 2 and prints the line to add. Use `--user` instead.
- When the file is new and not ignored, the command adds it to `.git/info/exclude` so it stays out of `git status`.
- `--user` edits the VS Code user settings. Set `GITINCOGNITO_VSCODE_USER_SETTINGS` to use another path.
- The file must be plain JSON. If it has comments or trailing commas, the command leaves it alone, exits with 2 and prints the line to add by hand.
- Other keys and array entries are kept. A copy of the old file is saved as `settings.json.incognito-backup`. A second run changes nothing.

To do it by hand, add this to your user or workspace settings:

```json
{
  "git.repositoryScanIgnoredFolders": [".incognito"]
}
```

With the setting on, the Source Control view shows only the public repo. The notes stay in the Explorer. To keep the second repository, do nothing. `git incognito sync` does the same job from the terminal.

## Other clients

Short answer: the notes worktree is a separate repository, so tools that list worktrees of the public repo do not list it. Tools that scan folders for nested repos may show it.

Only the VS Code and git CLI rows were checked by running them. Every other row comes from the vendor's documentation and was not tested. "Not documented" means the page we read does not say.

### The git CLI (tested)

In a scratch project linked with a dedicated store:

- `git worktree list` in the public repo prints only the public repo. It does not show `.incognito/`.
- `git status` in the public repo prints nothing. `.incognito/` is listed in `.git/info/exclude`, and `git status --ignored` shows it as ignored.
- `git worktree list` inside `.incognito/` shows the private store and the notes worktree (branch `proj/<name>`).

Why: the notes worktree belongs to the private store, not to the public repo. Git keeps each repo's worktree list in its own `.git/worktrees`.

### Table

| Client | What it likely shows | How to hide it | Source | Status |
| --- | --- | --- | --- | --- |
| VS Code | `.incognito/` as a second repository | `git.repositoryScanIgnoredFolders` (see above) | Checked in the Source Control view | Tested |
| git CLI | Nothing. Status stays clean, `git worktree list` omits it | Nothing to hide | [git-worktree](https://git-scm.com/docs/git-worktree) and a local run | Tested |
| JetBrains IDEs | Unclear. The docs say repos inside a project are added by hand ("repeat the previous steps for each directory") and say nothing about auto-detecting nested roots | Not documented. Do not add `.incognito/` as a Git root | [Set up a Git repository](https://www.jetbrains.com/help/idea/set-up-a-git-repository.html) | From docs, not tested |
| GitHub Desktop | Not documented. The getting-started page does not mention nested repos or worktrees | Not documented | [Getting started](https://docs.github.com/en/desktop/overview/getting-started-with-github-desktop) | From docs, not tested |
| Sourcetree | Not documented. The Atlassian get-started index does not mention worktrees | Not documented | [Get started with Sourcetree](https://confluence.atlassian.com/get-started-with-sourcetree) | From docs, not tested |
| GitKraken Desktop | Lists worktrees in the left panel. It does not say how it finds them. If it reads the public repo's worktree list, `.incognito/` is absent | Only the graph WIP rows: Preferences, Repo-Specific, Agents, clear "Show worktree WIP nodes in the graph". Left panel entries: not documented | [Worktrees](https://help.gitkraken.com/gitkraken-desktop/worktrees/) | From docs, not tested |
| Tower | Lists "all of your project's Worktrees" in the sidebar. Detection is not explained | Not documented | [Worktrees](https://www.git-tower.com/help/mac/worktrees) | From docs, not tested |
| Fork | Not documented. The site lists submodules but not worktrees or nested repos | Not documented | [fork.dev](https://fork.dev/) | From docs, not tested |
| Zed | Repos directly under the project root activate at once. Deeper ones activate when you open a file in them | No hide setting documented. `file_scan_depth` changes only when a repo activates | [Git in Zed](https://zed.dev/docs/git) | From docs, not tested |
| Neovim with fugitive | Fugitive acts on buffers that are part of a Git repo. It does not document how it picks the repo for nested ones. A note edited in `.incognito/` is likely treated as part of the notes repo | Not documented | [fugitive.txt](https://raw.githubusercontent.com/tpope/vim-fugitive/master/doc/fugitive.txt) | From docs, not tested |
| Neovim with gitsigns | Not documented. The README does not explain repo discovery or nested repos | Not documented. `attach_to_untracked` appears in the example config without a description | [README](https://raw.githubusercontent.com/lewis6991/gitsigns.nvim/main/README.md) | From docs, not tested |
| lazygit | Has a worktrees panel and a submodules panel. Nested repos are not mentioned | Omit `worktrees` from `gui.sidePanels` to hide that panel | [Config.md](https://raw.githubusercontent.com/jesseduffield/lazygit/master/docs/Config.md) | From docs, not tested |

### What the docs did not answer

- None of the pages we read say whether the client follows `.git/info/exclude` for nested repos. That file only hides untracked files from `git status`. A client that scans folders for `.git` entries may ignore it.
- For clients marked "Not documented", open the project once and see. If `.incognito/` shows up and you find a setting that hides it, please send a pull request with the setting and the client version.
