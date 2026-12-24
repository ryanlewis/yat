# yat

A lightweight CLI for issue tracking, backed by plain YAML-frontmattered markdown files.

Items (stories, tasks, spikes) live as `.md` files in a directory. Each file carries YAML frontmatter describing its ID, priority, dependencies, and status. `yat` reads these files, builds a dependency graph, and surfaces what to work on next.

## Install

```sh
go install github.com/ryanlewis/yat@latest
```

Or build from source:

```sh
make build
```

## Quick start

Initialize a project:

```sh
yat init
```

This creates a `.yat.yaml` config and, if your items directory (default `spec/`) has no `.md` files directly in it, a sample item there. The interactive prompt offers tab completion for choosing a directory.

Items are loaded recursively, so you can organize them into subdirectories:

```
spec/
  stories/
    ST-001-auth-flow.md
  tasks/
    TK-001-setup-ci.md
  spikes/
    SP-001-evaluate-db.md
```

An item is any `.md` file with YAML frontmatter containing an `id` field. That's the only required field — everything else is optional:

```markdown
---
id: TK-001
---
```

Status defaults to `todo` when omitted. A more complete item might look like:

```markdown
---
id: TK-001
title: "Set up CI pipeline"
type: Task
priority: High
points: 3
dependencies: []
status: todo
phase: "1"
---

## Acceptance Criteria
- [ ] CI runs on every push
- [ ] Tests must pass before merge
```

You can write items by hand or create them with `yat add` (see [Adding items](#adding-items)).

Then use `yat` to track progress:

```sh
yat                  # in-progress and ready items at a glance
yat status           # overview of all items
yat list             # all items grouped by status
yat ready            # items with all dependencies met
yat next             # highest-priority ready item
yat show TK-001      # full details of an item
yat add "Fix login" --type Task  # create an item (TK-002 after TK-001)
yat start TK-001     # mark as in-progress
yat complete TK-001  # mark as done
yat blocked          # items waiting on dependencies
yat graph            # dependency graph by layer
yat skill list       # agent skill install state (see below)
```

## Adding items

`yat add` creates an item file:

```sh
yat add "Write integration tests" --type Task --priority High --dep TK-001
# Added TK-002 at spec/tasks/TK-002-write-integration-tests.md
```

- **ID**: the next number for the prefix that existing items of the same `--type` use, keeping their zero-padding (`TK-007` after `TK-006`). `--prefix BG-` numbers from another prefix (`BG-001` if none exist yet). `--id` sets the id exactly; an id that already exists is an error. If no prefix can be inferred, pass `--prefix` or `--id`.
- **Location**: `<ID>-<slug>.md`, where the slug is the title in lowercase, its words joined with hyphens. The file goes in the folder where most items of that type live, or the items directory root if there are none. An existing file is never overwritten.
- **Fields**: `--type` (written in the casing existing items use, so `task` becomes `Task`), `--priority`, `--points`, `--dep` (repeatable), `--phase`, and `--status` (default: the first `initial` status, `todo` unless configured). Keys follow `field_aliases`.
- **Body**: `--body "..."`, piped in (`cat notes.md | yat add "Title"`), or redirected from a file (`yat add "Title" < notes.md`). Otherwise the body is empty. When `--body` is given, even as `--body ""`, stdin is not read.

`yat add` is refused when the project is `readonly`.

## Completing items

When you complete an item, yat tells you what's now available:

```
$ yat complete TK-001
Completed TK-001: Set up CI pipeline

Now unblocked:
  TK-002  Write integration tests

Still blocked (partial deps resolved):
  TK-003  Deploy to staging (waiting on: TK-002)
```

## Item fields

| Field          | Description                                 |
|----------------|---------------------------------------------|
| `id`           | Unique identifier (e.g. `ST-001`, `TK-002`) |
| `title`        | Short description                           |
| `type`         | `Story`, `Task`, `Spike`, or any other label |
| `priority`     | `Critical`, `High`, `Medium`, or `Low`      |
| `points`       | Effort estimate (integer)                   |
| `dependencies` | List of IDs this item depends on            |
| `status`       | `todo`, `in-progress`, or `done` (customizable, see below) |
| `phase`        | Grouping label for phased delivery          |

## Mixing items with other markdown

yat scans all `.md` files in the items directory. Files without frontmatter or without an `id` field are silently skipped, so plain markdown notes can coexist alongside items. A file that yat cannot read, whose frontmatter is not a YAML mapping, or that opens frontmatter with a `---` line but has no closing `---` line, is skipped with a warning. The closing line may have trailing spaces or tabs.

To explicitly tell yat to skip a file that has frontmatter, add a `yat` directive:

```markdown
---
title: "Sprint retro notes"
yat: ignore
---

These notes won't be loaded by yat.
```

The `yat` field accepts a comma-delimited list of directives. Currently supported:

| Directive | Effect                          |
|-----------|---------------------------------|
| `ignore`  | File is silently skipped by yat |

## Validation

yat catches common mistakes at load time:

- **Duplicate IDs** — two files with the same `id` field is an error.
- **Unknown dependencies** — referencing an ID that doesn't exist in any file.
- **Circular dependencies** — `A → B → A` is detected and reported with the involved IDs.
- **Invalid frontmatter** — YAML that does not parse, or a field of the wrong type (`points: lots`), is an error, even in a file with no `id`.
- **Invalid status/priority** — values not in the recognized set are rejected with the file path.

## Configuration

| Flag / Env            | Default | Description                 |
|-----------------------|---------|-----------------------------|
| `--dir`               | `spec`  | Path to the items directory |
| `YAT_DIR`             | `spec`  | Same, via environment       |
| `-j` / `--json`       | `false` | Output as JSON              |

### Project config file

Instead of passing `--dir` every time, create a `.yat.yaml` (or `.yat.yml`) in your project root — or run `yat init` to generate one:

```yaml
dir: issues
readonly: true  # prevent add/start/complete from writing item files (useful for CI, shared boards, or AI agents that shouldn't mutate)
```

yat searches from the current directory upward, so the config works from any subdirectory. The `dir` field supports `~` for the home directory.

For per-machine overrides that shouldn't be committed, use `.yat.local.yaml` (or `.yat.local.yml`) — these take priority over the shared config. yat reads only the first config file it finds in a folder, so a local file replaces the shared one next to it instead of adding to it.

When `--dir` or `dir` sets the items directory, yat also looks for a config file in that directory and the folders above it, and takes from it any setting the first one leaves out. `readonly: true` in either one applies.

**Resolution order:** `--dir` / `YAT_DIR` → `.yat.local.yaml` → `.yat.local.yml` → `.yat.yaml` → `.yat.yml` → `spec`

### Custom statuses

By default, yat recognizes these status values grouped into three categories:

| Group     | Default values                          |
|-----------|-----------------------------------------|
| `done`    | `done`, `complete`, `completed`, `closed` |
| `active`  | `in-progress`, `active`, `started`      |
| `initial` | `todo`, `draft`, `backlog`, `new`       |

Override them in `.yat.yaml` to fit your workflow:

```yaml
statuses:
  done: [done, shipped]
  active: [wip]
  initial: [idea, ready]
```

The first entry in each group is the default for transitions (`yat start` uses the first `active` status, `yat complete` uses the first `done` status). New items, and items with no status, get the first `initial` status.

A group you omit or leave empty keeps its default values, minus any you used in another group.

### Field aliases

If your frontmatter uses different field names, map them to the canonical names:

```yaml
field_aliases:
  status: state
  priority: severity
```

This tells yat to read the `state` field as `status` and `severity` as `priority`.

An alias may be another field's name: a key that is an alias is always read as the field it stands for (`priority: status` reads `status` as the priority). When a file has both a field's own key and its alias, the field's own key is read.

### Phases

The active phase is the first phase that still has items to finish. `yat ready` and `yat next` put items in the active phase first, then items with no phase, then items in other phases. Within each of these they go by priority.

Phases are in alphabetical order unless you set the order:

```yaml
phases: [design, build, launch]
```

With `phases` set, a phase that is not in the list is never the active one.

## JSON output

All commands support `--json` for machine-readable output, useful for scripting or piping into other tools:

```sh
yat status --json | jq '.ready_now'
yat graph --json | jq '.layers'
```

## Agent skill

yat ships an agent skill inside the binary: a `SKILL.md` that tells an AI coding agent when to use yat and how (safe and writing commands, the workflow loop, JSON shapes, common errors). Install it so the agent finds it on its own:

```sh
yat skill install claude    # ~/.claude/skills/yat/ ($CLAUDE_CONFIG_DIR is honored)
yat skill install codex     # ~/.codex/skills/yat/ ($CODEX_HOME is honored)
yat skill install pi        # ~/.pi/agent/skills/yat/ ($PI_CODING_AGENT_DIR is honored)
yat skill list              # each agent, its path, and whether the skill is installed
yat skill uninstall claude  # removes only yat's own files
```

`--path DIR` installs into a directory of your choice, such as a project-local `.claude/skills/yat`. Install asks before overwriting and uninstall asks before removing; pass `-y` to skip the prompt (required when not at a terminal, or with `--json`).

For an agent yat has no adapter for, `yat skill show` prints the rendered `SKILL.md` to paste into its prompt. `yat agents` prints the same thing.

`yat init` detects `CLAUDE.md` and `AGENTS.md` in your project root and offers to append a short pointer to them: a heading, the core loop (`yat next`, `yat start <id>`, `yat complete <id>`) and a note to run `yat skill show` for the full guide. It does not install the skill.

## Development

```sh
make test      # run tests with race detection
make lint      # golangci-lint
make coverage  # write an HTML coverage report to coverage.html
make crap      # top 20 functions by CRAP score (CRAP_TOP=N for more)
```

## License

MIT
