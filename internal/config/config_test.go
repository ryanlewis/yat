package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ryanlewis/yat/internal/config"
)

func TestLoad_NoFile(t *testing.T) {
	t.Chdir(t.TempDir())

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Dir != "" {
		t.Fatalf("expected empty Dir, got %q", cfg.Dir)
	}
}

func TestLoad_WithDir(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte("dir: /absolute/path/to/spec\n")
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Dir != "/absolute/path/to/spec" {
		t.Fatalf("expected /absolute/path/to/spec, got %q", cfg.Dir)
	}
}

func TestLoad_TildeExpansion(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte("dir: ~/notes/project/spec\n")
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	cfg, loadErr := config.Load()
	if loadErr != nil {
		t.Fatalf("unexpected error: %v", loadErr)
	}

	want := filepath.Join(home, "notes", "project", "spec")
	if cfg.Dir != want {
		t.Fatalf("expected %q, got %q", want, cfg.Dir)
	}
}

func TestLoad_YmlExtension(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte("dir: /path/from/yml\n")
	if err := os.WriteFile(filepath.Join(dir, ".yat.yml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Dir != "/path/from/yml" {
		t.Fatalf("expected /path/from/yml, got %q", cfg.Dir)
	}
}

func TestLoad_YamlTakesPrecedence(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), []byte("dir: /from-yaml\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, ".yat.yml"), []byte("dir: /from-yml\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Dir != "/from-yaml" {
		t.Fatalf("expected /from-yaml to take precedence, got %q", cfg.Dir)
	}
}

func TestLoad_AncestorDirectory(t *testing.T) {
	root := t.TempDir()

	content := []byte("dir: /from-ancestor\n")
	if err := os.WriteFile(filepath.Join(root, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	subdir := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(subdir, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Chdir(subdir)

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Dir != "/from-ancestor" {
		t.Fatalf("expected /from-ancestor, got %q", cfg.Dir)
	}
}

func TestLoad_ClosestConfigWins(t *testing.T) {
	root := t.TempDir()

	if err := os.WriteFile(filepath.Join(root, ".yat.yaml"), []byte("dir: /from-root\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	child := filepath.Join(root, "child")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(child, ".yat.yaml"), []byte("dir: /from-child\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(child)

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Dir != "/from-child" {
		t.Fatalf("expected /from-child (closest), got %q", cfg.Dir)
	}
}

func TestLoad_LocalOverridesShared(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), []byte("dir: /shared\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, ".yat.local.yaml"), []byte("dir: /local\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Dir != "/local" {
		t.Fatalf("expected /local to override /shared, got %q", cfg.Dir)
	}
}

func TestLoad_LocalYmlExtension(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	if err := os.WriteFile(filepath.Join(dir, ".yat.local.yml"), []byte("dir: /local-yml\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Dir != "/local-yml" {
		t.Fatalf("expected /local-yml, got %q", cfg.Dir)
	}
}

func TestLoad_ReadOnly(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte("readonly: true\n")
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !cfg.ReadOnly {
		t.Fatal("expected ReadOnly to be true")
	}
}

func TestLoad_ReadOnlyDefault(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte("dir: /some/path\n")
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.ReadOnly {
		t.Fatal("expected ReadOnly to default to false")
	}
}

func TestLoad_Statuses(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte(`statuses:
  done: [done, shipped]
  active: [in-progress, review]
  initial: [backlog]
`)
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(cfg.Statuses.Done) != 2 || cfg.Statuses.Done[0] != "done" || cfg.Statuses.Done[1] != "shipped" {
		t.Errorf("Done = %v", cfg.Statuses.Done)
	}
	if !cfg.Statuses.IsDone("shipped") {
		t.Error("expected IsDone(shipped) = true")
	}
	if !cfg.Statuses.IsActive("review") {
		t.Error("expected IsActive(review) = true")
	}
	if cfg.Statuses.DefaultInitial() != "backlog" {
		t.Errorf("DefaultInitial = %q, want backlog", cfg.Statuses.DefaultInitial())
	}
}

func TestLoad_FieldAliases(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte(`field_aliases:
  status: state
  dependencies: blocks
`)
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.FieldAliases["status"] != "state" {
		t.Errorf("FieldAliases[status] = %q, want state", cfg.FieldAliases["status"])
	}
}

func TestLoad_StatusesDuplicateGroup(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte(`statuses:
  done: [done, shipped]
  active: [shipped]
  initial: [draft]
`)
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error for duplicate status across groups")
	}
}

func TestLoad_InvalidAliasKey(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte(`field_aliases:
  bogus: state
`)
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error for invalid alias key")
	}
}

// yaml.v3 panics on a list used as a key next to a merge key.
func TestLoad_ListAsKeyWithMergeKey(t *testing.T) {
	tests := []struct{ name, content string }{
		{"top level", "? [a]\n: b\n<<: {dir: x}\n"},
		{"field_aliases", "field_aliases:\n  ? [a]\n  : b\n  <<: {status: state}\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)

			path := filepath.Join(dir, ".yat.yaml")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}

			want := "parsing config " + path + ": yaml: runtime error: hash of unhashable type []interface {} " +
				"(is a list or mapping used as a key?)"

			if _, err := config.Load(); err == nil || err.Error() != want {
				t.Errorf("err = %v, want %q", err, want)
			}
		})
	}
}

func TestDefaults_NoStatusesKey(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte("dir: /some/path\n")
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantDone := []string{"done", "complete", "completed", "closed"}
	if len(cfg.Statuses.Done) != len(wantDone) || cfg.Statuses.Done[0] != "done" {
		t.Errorf("expected default Done = %v, got %v", wantDone, cfg.Statuses.Done)
	}
	wantActive := []string{"in-progress", "active", "started"}
	if len(cfg.Statuses.Active) != len(wantActive) || cfg.Statuses.Active[0] != "in-progress" {
		t.Errorf("expected default Active = %v, got %v", wantActive, cfg.Statuses.Active)
	}
	wantInitial := []string{"todo", "draft", "backlog", "new"}
	if len(cfg.Statuses.Initial) != len(wantInitial) || cfg.Statuses.Initial[0] != "todo" {
		t.Errorf("expected default Initial = %v, got %v", wantInitial, cfg.Statuses.Initial)
	}
}

func TestStatusGroups_AllValid(t *testing.T) {
	sg := config.StatusGroups{
		Done:    []string{"done", "shipped"},
		Active:  []string{"in-progress"},
		Initial: []string{"draft"},
	}

	all := sg.AllValid()
	if len(all) != 4 {
		t.Errorf("AllValid returned %d items, want 4", len(all))
	}
}

func TestMergeFrom(t *testing.T) {
	primary := config.Config{
		Dir:          "/primary",
		FieldAliases: map[string]string{"status": "current"},
	}

	secondary := config.Config{
		Dir:      "/secondary",
		ReadOnly: true,
		Statuses: config.StatusGroups{
			Done:    []string{"shipped"},
			Active:  []string{"wip"},
			Initial: []string{"new"},
		},
		Phases:       []string{"alpha", "beta"},
		FieldAliases: map[string]string{"status": "condition", "priority": "urgency"},
	}

	primary.MergeFrom(&secondary)

	if primary.Dir != "/primary" {
		t.Errorf("Dir: expected /primary, got %s", primary.Dir)
	}

	if !primary.ReadOnly {
		t.Error("ReadOnly: expected true via OR")
	}

	if !primary.Statuses.IsDone("shipped") {
		t.Error("Statuses: expected secondary statuses")
	}

	if len(primary.Phases) != 2 || primary.Phases[0] != "alpha" {
		t.Errorf("Phases: expected secondary phases, got %v", primary.Phases)
	}

	if primary.FieldAliases["status"] != "current" {
		t.Errorf("FieldAliases: expected primary status alias, got %q", primary.FieldAliases["status"])
	}

	if primary.FieldAliases["priority"] != "urgency" {
		t.Errorf("FieldAliases: expected secondary priority alias, got %q", primary.FieldAliases["priority"])
	}
}

func TestMergeFrom_NilAliases(t *testing.T) {
	primary := config.Config{}
	secondary := config.Config{
		FieldAliases: map[string]string{"status": "current"},
	}

	primary.MergeFrom(&secondary)

	if primary.FieldAliases["status"] != "current" {
		t.Errorf("expected alias from secondary, got %q", primary.FieldAliases["status"])
	}
}

func TestMergeFrom_EmptySecondary(t *testing.T) {
	primary := config.Config{
		Dir:    "/primary",
		Phases: []string{"v1"},
	}

	empty := config.Config{}
	primary.MergeFrom(&empty)

	if primary.Dir != "/primary" {
		t.Errorf("Dir: expected /primary, got %s", primary.Dir)
	}

	if len(primary.Phases) != 1 {
		t.Errorf("Phases should be unchanged, got %v", primary.Phases)
	}
}

func TestLoadWithFallback_UsesItemsDir(t *testing.T) {
	t.Chdir(t.TempDir()) // cwd has no config

	itemsDir := t.TempDir()
	content := []byte("readonly: true\nfield_aliases:\n  id: localId\n")
	if err := os.WriteFile(filepath.Join(itemsDir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.LoadWithFallback(itemsDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !cfg.ReadOnly {
		t.Error("expected ReadOnly from items-dir config")
	}

	if cfg.FieldAliases["id"] != "localId" {
		t.Errorf("expected alias id→localId, got %q", cfg.FieldAliases["id"])
	}
}

func TestLoadWithFallback_CwdDirTakesPrecedence(t *testing.T) {
	cwdDir := t.TempDir()
	t.Chdir(cwdDir)

	cwdContent := []byte("dir: /from-cwd\n")
	if err := os.WriteFile(filepath.Join(cwdDir, ".yat.yaml"), cwdContent, 0o644); err != nil {
		t.Fatal(err)
	}

	itemsDir := t.TempDir()
	itemsContent := []byte("dir: /from-items\n")
	if err := os.WriteFile(filepath.Join(itemsDir, ".yat.yaml"), itemsContent, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.LoadWithFallback(itemsDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Dir != "/from-cwd" {
		t.Errorf("expected cwd dir to win, got %q", cfg.Dir)
	}
}

func TestLoadWithFallback_MergesConfigs(t *testing.T) {
	cwdDir := t.TempDir()
	t.Chdir(cwdDir)

	cwdContent := []byte("dir: /some/items\nfield_aliases:\n  status: state\n")
	if err := os.WriteFile(filepath.Join(cwdDir, ".yat.yaml"), cwdContent, 0o644); err != nil {
		t.Fatal(err)
	}

	itemsDir := t.TempDir()
	itemsContent := []byte("readonly: true\nphases:\n  - planning\n  - building\nfield_aliases:\n  status: condition\n  priority: urgency\n")
	if err := os.WriteFile(filepath.Join(itemsDir, ".yat.yaml"), itemsContent, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.LoadWithFallback(itemsDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Dir from CWD config.
	if cfg.Dir != "/some/items" {
		t.Errorf("expected dir from cwd, got %q", cfg.Dir)
	}

	// ReadOnly OR: items-dir sets true.
	if !cfg.ReadOnly {
		t.Error("expected readonly=true via OR semantics")
	}

	// Phases from items-dir (CWD has none).
	if len(cfg.Phases) != 2 || cfg.Phases[0] != "planning" {
		t.Errorf("expected phases from items-dir, got %v", cfg.Phases)
	}

	// FieldAliases: CWD's status→state wins, items-dir's priority→urgency fills gap.
	if cfg.FieldAliases["status"] != "state" {
		t.Errorf("expected cwd alias for status, got %q", cfg.FieldAliases["status"])
	}

	if cfg.FieldAliases["priority"] != "urgency" {
		t.Errorf("expected items-dir alias for priority, got %q", cfg.FieldAliases["priority"])
	}
}

func TestLoadWithFallback_SecondaryFromPrimaryDir(t *testing.T) {
	// CWD config points dir at a subdirectory; config exists in its parent.
	// No --dir flag (fallbackDir=""), so secondary search uses primary.Dir.
	root := t.TempDir()
	itemsDir := filepath.Join(root, "spec")
	if err := os.MkdirAll(itemsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Config near items: custom statuses.
	rootContent := []byte("statuses:\n  done: [shipped]\n  active: [wip]\n  initial: [new]\n")
	if err := os.WriteFile(filepath.Join(root, ".yat.yaml"), rootContent, 0o644); err != nil {
		t.Fatal(err)
	}

	// CWD config: just dir.
	cwdDir := t.TempDir()
	t.Chdir(cwdDir)

	cwdContent := []byte("dir: " + itemsDir + "\n")
	if err := os.WriteFile(filepath.Join(cwdDir, ".yat.yaml"), cwdContent, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.LoadWithFallback("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Dir != itemsDir {
		t.Errorf("expected dir=%s, got %s", itemsDir, cfg.Dir)
	}

	if !cfg.Statuses.IsDone("shipped") {
		t.Error("expected statuses from items-dir config to be merged")
	}
}

func TestLoadWithFallback_ReadOnlyOR(t *testing.T) {
	cwdDir := t.TempDir()
	t.Chdir(cwdDir)

	// CWD config omits readonly (defaults to false).
	cwdContent := []byte("dir: /items\n")
	if err := os.WriteFile(filepath.Join(cwdDir, ".yat.yaml"), cwdContent, 0o644); err != nil {
		t.Fatal(err)
	}

	itemsDir := t.TempDir()
	itemsContent := []byte("readonly: true\n")
	if err := os.WriteFile(filepath.Join(itemsDir, ".yat.yaml"), itemsContent, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.LoadWithFallback(itemsDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !cfg.ReadOnly {
		t.Error("expected readonly=true when items-dir config sets it")
	}
}

func TestLoadWithFallback_EmptyFallback(t *testing.T) {
	t.Chdir(t.TempDir())

	cfg, err := config.LoadWithFallback("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should get defaults when no config found anywhere.
	if len(cfg.Statuses.AllValid()) == 0 {
		t.Error("expected default statuses to be populated")
	}
}

func TestLoadWithFallback_AncestorOfItemsDir(t *testing.T) {
	t.Chdir(t.TempDir()) // cwd has no config

	root := t.TempDir()
	content := []byte("readonly: true\n")
	if err := os.WriteFile(filepath.Join(root, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	itemsDir := filepath.Join(root, "project", "items")
	if err := os.MkdirAll(itemsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.LoadWithFallback(itemsDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !cfg.ReadOnly {
		t.Error("expected config found in ancestor of items dir")
	}
}

func TestLoad_InvalidYAML(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte("dir: [invalid\n")
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestLoad_RelativeDirResolvesAgainstConfigFile(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	// Use the working directory's spelling of root (macOS resolves /var to /private/var).
	root, wdErr := os.Getwd()
	if wdErr != nil {
		t.Fatal(wdErr)
	}

	if err := os.WriteFile(filepath.Join(root, ".yat.yaml"), []byte("dir: spec\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	subdir := filepath.Join(root, "docs", "notes")
	if err := os.MkdirAll(subdir, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Chdir(subdir)

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := filepath.Join(root, "spec")
	if cfg.Dir != want {
		t.Fatalf("expected %q, got %q", want, cfg.Dir)
	}
}

func TestExpandTilde_OtherUserNotExpanded(t *testing.T) {
	// ~bob/x names another user's home; it must not become $HOME/bob/x.
	got, err := config.ExpandTilde("~bob/items")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got != "~bob/items" {
		t.Fatalf("expected path unchanged, got %q", got)
	}
}

func TestLoad_RelativeDirInWorkingDirectoryUnchanged(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), []byte("dir: spec\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Item paths in output are built from Dir, so it must stay relative here.
	if cfg.Dir != "spec" {
		t.Fatalf("expected %q, got %q", "spec", cfg.Dir)
	}
}

func TestValidate_DuplicateAliasErrorIsStable(t *testing.T) {
	aliases := map[string]string{"type": "kind", "phase": "kind", "title": "kind"}

	// The same error every run, whatever the map order.
	for range 20 {
		c := config.Config{FieldAliases: aliases}

		err := c.Validate()
		if want := `alias "kind" is used for both "phase" and "title"`; err == nil || err.Error() != want {
			t.Fatalf("err = %v, want %q", err, want)
		}
	}

	// An alias named after another field is allowed: that key then reads as the
	// aliased field.
	c := config.Config{FieldAliases: map[string]string{"type": "phase"}}
	if err := c.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestStatusGroups_DefaultsAndMembership(t *testing.T) {
	sg := config.StatusGroups{
		Done:    []string{"shipped", "dropped"},
		Active:  []string{"doing", "review"},
		Initial: []string{"backlog", "todo"},
	}

	if got := sg.DefaultDone(); got != "shipped" {
		t.Errorf("DefaultDone() = %q, want shipped", got)
	}

	if got := sg.DefaultActive(); got != "doing" {
		t.Errorf("DefaultActive() = %q, want doing", got)
	}

	if got := sg.DefaultInitial(); got != "backlog" {
		t.Errorf("DefaultInitial() = %q, want backlog", got)
	}

	tests := []struct {
		status                string
		initial, active, done bool
	}{
		{"backlog", true, false, false},
		{"todo", true, false, false},
		{"review", false, true, false},
		{"dropped", false, false, true},
		{"unknown", false, false, false},
		{"", false, false, false},
		{"Todo", false, false, false}, // matching is case-sensitive
	}

	for _, tt := range tests {
		if got := sg.IsInitial(tt.status); got != tt.initial {
			t.Errorf("IsInitial(%q) = %v, want %v", tt.status, got, tt.initial)
		}

		if got := sg.IsActive(tt.status); got != tt.active {
			t.Errorf("IsActive(%q) = %v, want %v", tt.status, got, tt.active)
		}

		if got := sg.IsDone(tt.status); got != tt.done {
			t.Errorf("IsDone(%q) = %v, want %v", tt.status, got, tt.done)
		}
	}
}

func TestLoad_MalformedConfigNamesFile(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(root, ".yat.yaml")
	if err := os.WriteFile(path, []byte("dir: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(sub)

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected an error for malformed config")
	}

	if !strings.Contains(err.Error(), path) {
		t.Errorf("error %q does not name %s", err, path)
	}
}

func TestLoad_InvalidConfigNamesFile(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(root, ".yat.yaml")
	content := []byte("statuses:\n  done: [shipped]\n  active: [shipped]\n  initial: [todo]\n")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(sub)

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected an error for invalid config")
	}

	want := "invalid config " + path + ": "
	if !strings.HasPrefix(err.Error(), want) {
		t.Errorf("error %q does not start with %q", err, want)
	}

	if !strings.Contains(err.Error(), `status "shipped" appears in both`) {
		t.Errorf("error %q lost the validation message", err)
	}
}

func TestLoadWithFallback_MergedConflictNamesBothFiles(t *testing.T) {
	cwdDir := t.TempDir()
	t.Chdir(cwdDir)

	cwdPath := filepath.Join(cwdDir, ".yat.yaml")
	if err := os.WriteFile(cwdPath, []byte("field_aliases:\n  title: name\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	itemsDir := t.TempDir()
	itemsPath := filepath.Join(itemsDir, ".yat.yaml")
	if err := os.WriteFile(itemsPath, []byte("field_aliases:\n  phase: name\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := config.LoadWithFallback(itemsDir)
	if err == nil {
		t.Fatal("expected an error for conflicting aliases")
	}

	for _, p := range []string{cwdPath, itemsPath} {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("error %q does not name %s", err, p)
		}
	}
}

func TestLoad_ReadErrorNamesPathOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".yat.yaml")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected an error reading a directory as config")
	}

	if n := strings.Count(err.Error(), path); n != 1 {
		t.Errorf("error %q names %s %d times, want once", err, path, n)
	}
}

func TestLoad_InvalidConfigWithRelativeDirNamesFileOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".yat.yaml")
	content := []byte("dir: spec\nstatuses:\n  done: [a]\n  active: [a]\n  initial: [b]\n")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected an error for invalid config")
	}

	if strings.Contains(err.Error(), "merged") {
		t.Errorf("error %q says the file was merged with another", err)
	}
}

func TestLoad_PartialStatuses(t *testing.T) {
	var (
		done    = []string{"done", "complete", "completed", "closed"}
		active  = []string{"in-progress", "active", "started"}
		initial = []string{"todo", "draft", "backlog", "new"}
	)

	tests := []struct {
		name, statuses string
		want           config.StatusGroups
	}{
		{"no groups", "{}", config.StatusGroups{Done: done, Active: active, Initial: initial}},
		{"all lists empty", "{done: [], active: [], initial: []}",
			config.StatusGroups{Done: done, Active: active, Initial: initial}},
		{"done only", "{done: [shipped]}",
			config.StatusGroups{Done: []string{"shipped"}, Active: active, Initial: initial}},
		{"active only", "{active: [wip]}",
			config.StatusGroups{Done: done, Active: []string{"wip"}, Initial: initial}},
		{"initial only", "{initial: [idea]}",
			config.StatusGroups{Done: done, Active: active, Initial: []string{"idea"}}},
		{"done and active", "{done: [shipped], active: [wip]}",
			config.StatusGroups{Done: []string{"shipped"}, Active: []string{"wip"}, Initial: initial}},
		{"done and initial", "{done: [shipped], initial: [idea]}",
			config.StatusGroups{Done: []string{"shipped"}, Active: active, Initial: []string{"idea"}}},
		{"active and initial", "{active: [wip], initial: [idea]}",
			config.StatusGroups{Done: done, Active: []string{"wip"}, Initial: []string{"idea"}}},
		{"explicit empty list", "{done: [shipped], active: [], initial: [idea]}",
			config.StatusGroups{Done: []string{"shipped"}, Active: active, Initial: []string{"idea"}}},
		{"default word used in another group", "{active: [new]}",
			config.StatusGroups{Done: done, Active: []string{"new"}, Initial: []string{"todo", "draft", "backlog"}}},
		{"first default words used in another group", "{initial: [in-progress, done]}",
			config.StatusGroups{
				Done:    []string{"complete", "completed", "closed"},
				Active:  []string{"active", "started"},
				Initial: []string{"in-progress", "done"},
			}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)

			content := []byte("statuses: " + tt.statuses + "\n")
			if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
				t.Fatal(err)
			}

			cfg, err := config.Load()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !reflect.DeepEqual(cfg.Statuses, tt.want) {
				t.Errorf("Statuses = %v, want %v", cfg.Statuses, tt.want)
			}
		})
	}
}

// When another group uses every default word of an omitted group, there is
// nothing left to fill it with, so the clash is reported.
func TestLoad_PartialStatusesNoDefaultLeft(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	content := []byte("statuses: {initial: [started, active, in-progress]}\n")
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := config.Load()
	if want := `status "started" appears in both active and initial groups`; err == nil ||
		!strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want it to contain %q", err, want)
	}
}

// Each status group comes from the project config if it sets that group, then
// from the config near the items, then from the defaults.
func TestLoadWithFallback_MergesStatusGroups(t *testing.T) {
	const allThree = "{done: [shipped], active: [wip], initial: [idea]}"

	tests := []struct {
		name, project, items string
		want                 config.StatusGroups
		wantErr              string
	}{
		{
			name: "items config fills the group the project omits", project: "{done: [shipped], initial: [idea]}",
			items: "{active: [wip]}",
			want:  config.StatusGroups{Done: []string{"shipped"}, Active: []string{"wip"}, Initial: []string{"idea"}},
		},
		{
			name: "project wins a group both set", project: "{done: [shipped]}",
			items: "{done: [closed], active: [wip]}",
			want: config.StatusGroups{
				Done: []string{"shipped"}, Active: []string{"wip"}, Initial: []string{"todo", "draft", "backlog", "new"},
			},
		},
		{
			name: "project sets all three", project: allThree,
			items: "{done: [a], active: [b], initial: [c]}",
			want:  config.StatusGroups{Done: []string{"shipped"}, Active: []string{"wip"}, Initial: []string{"idea"}},
		},
		{
			name: "project sets none", project: "{}", items: allThree,
			want: config.StatusGroups{Done: []string{"shipped"}, Active: []string{"wip"}, Initial: []string{"idea"}},
		},
		{
			name: "merged groups clash", project: "{done: [shipped]}", items: "{active: [shipped]}",
			wantErr: `status "shipped" appears in both done and active groups`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			projectDir, itemsDir := t.TempDir(), t.TempDir()
			t.Chdir(projectDir)

			projectPath := filepath.Join(projectDir, ".yat.yaml")
			content := "dir: " + itemsDir + "\nstatuses: " + tt.project + "\n"
			if err := os.WriteFile(projectPath, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}

			itemsPath := filepath.Join(itemsDir, ".yat.yaml")
			if err := os.WriteFile(itemsPath, []byte("statuses: "+tt.items+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			cfg, err := config.Load()
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected an error, got statuses %v", cfg.Statuses)
				}

				for _, want := range []string{tt.wantErr, projectPath, itemsPath} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error %q does not contain %q", err, want)
					}
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !reflect.DeepEqual(cfg.Statuses, tt.want) {
				t.Errorf("Statuses = %v, want %v", cfg.Statuses, tt.want)
			}
		})
	}
}
