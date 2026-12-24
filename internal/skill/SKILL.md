# yat (issue tracker)

yat is a CLI issue tracker. Items (stories, tasks, spikes) are Markdown files with YAML frontmatter, kept in an items directory (`spec/` by default, or the `dir` set in `.yat.yaml`). yat builds a dependency graph from them and tells you what to work on next.

## Safety

- **Safe to run freely**: `yat status`, `yat next`, `yat ready`, `yat show <id>`, `yat blocked`, `yat list`, `yat graph` only read item files. `yat skill list` and `yat skill show` write nothing.
- **Writes change item files in place**: `yat start <id>` and `yat complete <id>` rewrite the item's `status` field and keep the rest of the file as it was.
- **`yat add "<title>"` creates a new item file** and never overwrites one. Run it when asked to record new work.
- **Read-only projects**: when `.yat.yaml` has `readonly: true`, `add`, `start` and `complete` fail with `project is read-only (readonly: true in .yat.yaml)`. This is expected, not a fault. Do the work the item describes and skip the status update. Do not edit the config or the item's frontmatter to get around it.
- `yat init` creates `.yat.yaml`, an items directory if there is none and an example item if that directory has no `.md` files directly in it, and can append a short pointer to this skill to `CLAUDE.md` / `AGENTS.md` (a file that already has a `## yat (issue tracker)` section is skipped and listed under `skipped_agent_files` in `--json`). Run it only when asked.
- `yat skill install` / `yat skill uninstall` write to the agent's config directory. Do not run them unasked.

## Workflow

1. `yat status` — overview: counts by status and type, what is ready now.
2. `yat next` — the single highest-priority ready item, with its full body.
3. `yat start <id>` — mark it in progress.
4. Do the work the item body describes. `yat show <id>` re-reads it.
5. `yat complete <id>` — mark it done. Read the "Now unblocked" part of the output.
6. Repeat from step 2.

Let `yat next` choose rather than picking items yourself. It puts items in the active phase first, then goes by priority (Critical > High > Medium > Low), and respects dependency order. An item is ready only when every item in its `dependencies` is done; `yat start` refuses a blocked item with `cannot start <id>: blocked by <ids>`.

## Commands

| Command | What it does |
| --- | --- |
| `yat status` | Overview of all items: counts, points, ready set, deepest layer. |
| `yat next` | The highest-priority ready item, including its body. |
| `yat ready` | Every item ready to work on. `-a` / `--all` also lists in-progress items. |
| `yat show <id>` | Full details and body of one item. |
| `yat add "<title>"` | Create an item. Flags: `--type`, `--priority`, `--points`, `--dep <id>` (repeatable), `--phase`, `--status`, `--body`, `--id`, `--prefix`. Writes. |
| `yat start <id>` | Mark an item in progress. Writes. |
| `yat complete <id>` | Mark an item done and report what it unblocked. Writes. |
| `yat blocked` | Items that cannot start yet, and what each waits on. |
| `yat list` | All items grouped by status. `-p` / `--phase <name>` filters; `-p active` is the current phase. |
| `yat graph` | The dependency graph as topological layers. |
| `yat init [<dir>]` | Set up a new project in the current directory. |

Global flags: `--dir <path>` (or `$YAT_DIR`) points at the items directory and overrides `.yat.yaml`; `-j` / `--json` switches output to JSON.

## Output and `--json`

Always pass `--json` when you parse output. The shapes you will use most:

- `yat status --json` — `{"total_items", "total_points", "by_type", "by_status", "active_phase", "by_phase", "ready_now": [ids], "deepest_layer", "deepest_items"}`.
- `yat next --json` — `{"id", "title", "priority", "type", "points", "phase", "file_path", "extra", "body"}`, or `null` when nothing is ready. `extra` holds the item's other frontmatter fields and appears only when it has some.
- `yat ready --json` — `[{"id", "priority", "type", "status", "title"}]`.
- `yat --json` (dashboard) — `{"project_found", "dir", "counts", "in_progress": [...], "in_progress_more", "ready": [...], "ready_more", "phase"}`; both lists hold at most five items, and `*_more` counts the rest.
- `yat show <id> --json` — the item, including `dependencies`, `status` and `body`.
- `yat add "<title>" --json` — `{"id", "path", "title", "type", "priority", "points", "dependencies", "status", "phase", "body"}`.
- `yat complete <id> --json` — `{"id", "title", "unblocked": [{"id", "title"}], "still_blocked": [{"id", "title", "waiting_on"}]}`.
- `yat blocked --json` — `[{"id", "title", "waiting_on": [ids]}]`.
- `yat graph --json` — `{"layers": [[ids]], "edges": [{"from", "to"}]}`.
- `yat init --json` — `{"config_file", "dir", "created", "sample_item", "agent_files", "skipped_agent_files"}`; the last three appear only when set. Its questions and plan go to stderr, so stdout holds only this object; if the plan is declined, stdout is empty.

Errors are not JSON: they print `error: <message>` to stderr and exit 1, with or without `--json`. A usage error (an unknown command or flag, a missing argument) prints `yat: error: <message>` to stderr and the usage text to stdout, and exits 80. Branch on the exit status.

A `.md` file or subfolder yat cannot read, or a file whose frontmatter is not a YAML mapping or has no closing `---` line, is skipped with `warning: skipping <path>: <reason>` on stderr. The command still runs and stdout (including `--json`) is unaffected. Frontmatter that is not valid YAML, or has a field of the wrong type (`points: lots`), is an error instead: no item command works until that file is fixed.

## Common flows

Pick up the next item and read it:

```sh
id=$(yat next --json | jq -r '.id // empty')
[ -n "$id" ] && yat show "$id" --json | jq -r '.body'
```

Work it end to end:

```sh
yat start "$id"
# ... do the work ...
yat complete "$id" --json | jq -r '.unblocked[].id'
```

Record new work that depends on an existing item:

```sh
id=$(yat add "Write the migration" --type Task --dep TK-004 --body "Details..." --json | jq -r '.id')
```

The id is the next number for the prefix items of that `--type` use (`TK-007` after `TK-006`). The body comes from `--body`, or from stdin when it is piped in. Pass `--body ""` for an empty body when your stdin may be an open pipe, so yat does not wait on it.

See what is ready and what is stuck:

```sh
yat status --json | jq '.ready_now'
yat blocked --json | jq -r '.[] | "\(.id) waits on \(.waiting_on | join(", "))"'
```

## Errors to expect

- `items directory "spec" not found.` (followed by a hint to run `yat init`) — there is no items directory where yat looked. Run `yat init` to create a project (only if asked), or pass `--dir <path>` to point at an existing one.
- `project is read-only (readonly: true in .yat.yaml)` — see Safety: do the work, skip the status update.
- `cannot pick an id: no items of type "<type>" have a numbered id; pass --prefix (e.g. --prefix TK-) or --id` — `yat add` has nothing to number from. Pass `--prefix` or `--id`.
- `cannot pick an id: skipped as unreadable and may hold the next <prefix> id: <paths>; make them readable or pass --id` — `yat add` skipped files or folders (see the warnings) that may hold the id it would pick. A skipped file whose name starts with an id of the prefix (`TK-009-fix-login.md`), no wider than the prefix's ids (4 digits when there are none), counts as holding that id and does not block. Fix the paths or pass `--id`.
- `item "<id>" may already exist in <file>, which was skipped as unreadable; make it readable or pass another --id` — `yat add --id` names an id that a skipped file's name starts with (followed by `-` or `.`). Fix the file or choose another `--id`.
- `item "<id>" already exists` / `refusing to overwrite <file>` — `yat add` would collide with an existing item or file. Choose another `--id`.
- `<write error> (the new contents are in <dir>/.yat-<n>.tmp)` — `yat start` or `yat complete` could not swap the item for a new file, and writing it in place failed too. The item may be partly written; the named temp file holds its full new contents. Tell the user; do not copy it over the item or delete it unless asked.
- `timed out waiting for another yat command to finish in <dir>` — another `yat add`, `yat start` or `yat complete` held the items directory's lock for over 10 seconds. Running these at the same time is safe (concurrent adds take distinct ids); retry.
- `warning: could not lock <dir>: <reason>; continuing without a lock` (stderr) — the items directory's filesystem cannot lock (some network or FUSE mounts), or on Windows the folder cannot hold the lock file. The command still ran. Do not run `yat add`, `yat start` or `yat complete` in parallel there.
- `item <id> has unknown dependency "<dep>"` — no item has that id. When files were skipped, it ends `(N files were skipped as unreadable; see warnings)`: the item may be in one of them.
- `dependency "<id>" not found` — a `--dep` names no item. Check it with `yat list --json`. When files were skipped, it ends `(N files were skipped as unreadable; see warnings)`, or, when a skipped file's name starts with the id (followed by `-` or `.`), `; it may be in <file>, which was skipped as unreadable`: fix that file.
- `item "<id>" not found` — check the ID with `yat list --json`. IDs are matched exactly.
- `cannot start <id>: blocked by <ids>` — finish the listed items first, or ask which to do.
- `item <id> is already done` — nothing to do; move on with `yat next`.
- `cannot update status in <file>: its value is not a one-line scalar; edit it by hand` — the status is written over several lines or uses a YAML anchor, so yat left the file untouched. Tell the user; do not rewrite the frontmatter yourself unless asked.
- `cannot update status in <file>: status key form not supported for writing; use a plain status: key` — the key is a YAML alias (`*s`), or is written in a form such as `? status` or `"st\x61tus"` and its value spans lines, carries an anchor or tag, or has no `:` line, or the frontmatter is one `{...}` mapping yat cannot update without touching other fields, so yat left the file untouched. Tell the user; do not rewrite the frontmatter yourself unless asked.
