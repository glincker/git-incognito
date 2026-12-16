# Hide and show the private layer

`git incognito off` hides your private layer from tools. `git incognito on` brings it back exactly as it was.

Use it before a screen share, a build that scans the folder, or a tool you do not want reading your notes. Teammates never see the layer anyway.

## Commands

```
git incognito off [--project dir] [--force] [--json]
git incognito on  [--project dir] [--json]
```

## What off does

- Removes the links and generated files that `adapters apply` created.
- Removes the pointer block from `CLAUDE.local.md` (the file goes away if the block was all it held).
- Saves what it removed in `~/.incognito/state/<name>.hidden.json`, local to this machine.

## What off leaves alone

- The notes branch, the store and the `.incognito/` folder with your notes.
- The git exclude entries. They stay so a half restored tree never shows up in `git status`.
- Files you edited by hand. They are reported as kept.

## Safety rules

- `off` refuses when the notes worktree has unsynced changes. Run `sync`, or pass `--force`. Force never touches note content.
- `on` writes nothing if a tracked or foreign file sits where a link belongs. It exits 2 and stays hidden.
- Nothing is written through a symlink that leaves the project.
- Both commands are safe to repeat.
- After `off` then `on`, the tree is byte-identical, including text you wrote around the pointer block.

## While hidden

| Command | Behavior |
| --- | --- |
| `status` | Shows `hidden=true` (`"hidden": true` in JSON). |
| `doctor` | Warns that the layer is hidden. |
| `sync` | Works as usual. It reads `.incognito/`, which stays in place. |
| guard hooks and `guard check` | Keep blocking leaks. They compare against the notes, not the links. |
| `adapters apply` | Avoid it. It would recreate files that `off` removed. |

Tools that scan the project folder can still find `.incognito/`. It is git-ignored but not invisible on disk.

Exit codes: 0 ok, 1 error, 2 unsafe state.
