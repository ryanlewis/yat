# CLAUDE.md

## What is yat?

yat (YAML tracker) is a lightweight CLI issue tracker. Items (stories, tasks, spikes) are YAML-frontmattered markdown files. yat builds a dependency graph from these files and surfaces what to work on next.

## Commands

```sh
make build       # build binary to ./yat
make test        # go test -v -race -count=1 -coverprofile=coverage.out ./..., then merges e2e coverage
make lint        # golangci-lint run
make coverage    # generate HTML coverage report
make clean       # remove binary, coverage files
make crap        # top 20 functions by CRAP score (CRAP_TOP=N for more)
```

Run a single test:

```sh
go test -v -race -run TestReady_AllTodo ./internal/graph/
```

## Architecture

```
main.go              Kong CLI entry point, global flags (--dir, --json)
internal/
  item/              Parsing, types, and mutation of YAML-frontmattered .md files
    types.go         Item struct, Status/Priority enums with validation
    parse.go         Frontmatter extraction and field validation
    load.go          Recursive directory walk, bulk loading
    mutate.go        In-place status updates (rewrites frontmatter, preserves body)
    create.go        New item files, never replacing an existing one
    lock.go          Items directory lock for commands that write (lock_unix.go, lock_other.go)
    owner_unix.go    Keeps a rewritten file's owner and group (owner_other.go: no-op)
  graph/             Dependency graph (Kahn's algorithm for topological layers)
    graph.go         Build, Ready, ReadyAll, Blocked, WaitingOn, UnblockedBy, cycle detection
  config/            Project config file loading (.yat.yaml / .yat.local.yaml)
    config.go        Load with directory traversal, tilde expansion
  skill/             Bundled agent skill (embedded SKILL.md) and per-agent install adapters
    skill.go         Name/Description constants, Render, registry, Install/Uninstall/Exists
    claude.go        One adapter per agent (also codex.go, pi.go)
    SKILL.md         Skill body, go:embed-ed; also what `yat agents` prints
  tools/crap/        `make crap` helper: joins gocyclo and cover -func output, ranks by CRAP
  cmd/               One file per command; Run(*RunContext) error, except init, agents and skill (see below)
    context.go       RunContext: loads items, builds graph, shared by the other commands
    style.go         Terminal colors, column padding, Markdown rendering
```

**Data flow:** `main.go` → `config.LoadWithFallback(dir)` → `cmd.NewRunContext` (`cmd.NewLockedRunContext` for `add`, `start` and `complete`) → `item.LoadAllWithOptions` → `graph.Build` → command `.Run(rc)`.

`init`, `agents` and `skill` are special-cased in `main.go` — they run before config loading and bypass `RunContext` entirely.

Every command supports text and `--json` output modes. Text columns are padded by display width (`padWidth` in `style.go`); JSON goes through `encoding/json`.

## Project Config (`.yat.yaml`)

yat looks for a project config file to set defaults (e.g. the items directory). On startup it searches from the current directory up to the filesystem root for the first match in this priority order:

1. `.yat.local.yaml` — per-machine overrides (gitignore this)
2. `.yat.local.yml`
3. `.yat.yaml` — shared project config (commit this)
4. `.yat.yml`

If `--dir` or that file's `dir` sets the items directory, it then searches the same way from there and fills in any setting the first file leaves out. `readonly: true` in either file applies. `--dir` overrides only `dir`; the other settings still apply.

The config file is YAML with these fields:

```yaml
dir: path/to/items   # equivalent to --dir; supports ~ for home directory
readonly: true       # prevents yat add/start/complete from writing item files
statuses:            # replaces the default values of each group it sets
  done: [done]
  active: [in-progress]
  initial: [todo]
phases: [a, b]       # phase order; alphabetical when not set
field_aliases:       # field name: the key item files use for it
  status: state
```

Resolution order for the items directory: `--dir` flag / `YAT_DIR` env → config file `dir` → default `spec`.

## Conventions

- US English as enforced by `misspell` linter.
- Items are called "items" everywhere — not "specs", "issues", or "tickets".
- The `--dir` flag (env `YAT_DIR`, default `spec`) points to the items directory.
- Linting: golangci-lint (see `.golangci.yml`). Max line length 120, cyclomatic complexity 15, cognitive complexity 20.
- All new CLI output must support `--json` mode.
- Update `internal/skill/SKILL.md` whenever a command's surface changes (added, removed or renamed commands, flags, JSON fields, error messages). The skill ships inside the binary and drifts silently otherwise.
