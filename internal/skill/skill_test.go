package skill

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// allAgents is the set of registered agent names exercised by the table-driven
// tests below. Add a new agent here when adding it to the registry.
var allAgents = []string{claudeName, codexName, piName}

// coreCommands must each appear in the skill body, so dropping a command's
// docs fails CI.
var coreCommands = []string{
	"yat status", "yat next", "yat ready", "yat show", "yat start", "yat complete",
	"yat blocked", "yat list", "yat graph", "yat init",
}

func TestBodyNonEmpty(t *testing.T) {
	if strings.TrimSpace(Body()) == "" {
		t.Fatal("Body() is empty")
	}
}

func TestRenderIsSelfContained(t *testing.T) {
	out := Render()
	if !strings.HasPrefix(out, "---\nname: "+Name+"\n") {
		t.Errorf("Render missing shared frontmatter prefix:\n%s", out[:min(len(out), 80)])
	}
	if !strings.Contains(out, "description: "+Description) {
		t.Error("Render missing shared description")
	}
	if !strings.Contains(out, Body()) {
		t.Error("Render missing body")
	}
}

func TestAgentRenderFrontmatterAndCommands(t *testing.T) {
	for _, name := range allAgents {
		t.Run(name, func(t *testing.T) {
			a, err := Lookup(name)
			if err != nil {
				t.Fatalf("Lookup(%s): %v", name, err)
			}
			files := a.Files()
			raw, ok := files[skillFileName]
			if !ok {
				t.Fatalf("%s files missing SKILL.md: %v", name, keys(files))
			}
			content := string(raw)

			if !strings.HasPrefix(content, "---\n") {
				t.Fatalf("SKILL.md must start with YAML frontmatter, got: %q", content[:min(len(content), 40)])
			}
			end := strings.Index(content[4:], "\n---\n")
			if end < 0 {
				t.Fatal("SKILL.md frontmatter not closed")
			}
			frontmatter := content[:4+end]
			for _, need := range []string{"name: yat", "description:"} {
				if !strings.Contains(frontmatter, need) {
					t.Errorf("frontmatter missing %q:\n%s", need, frontmatter)
				}
			}
			for _, cmd := range coreCommands {
				if !strings.Contains(content, cmd) {
					t.Errorf("SKILL.md missing reference to %q", cmd)
				}
			}
		})
	}
}

func TestLookupUnknown(t *testing.T) {
	_, err := Lookup("bogus-agent")
	if err == nil {
		t.Fatal("expected error for unknown agent")
	}
	if !strings.Contains(err.Error(), "supported") {
		t.Errorf("error should list supported agents: %v", err)
	}
}

func TestAgentsSorted(t *testing.T) {
	// Repeated, as the registry is a map, which Go walks in random order.
	for range 200 {
		if got, want := AgentNames(), "claude, codex, pi"; got != want {
			t.Fatalf("AgentNames = %q, want %q", got, want)
		}
	}
}

// fakeHome stands in for $HOME in the DefaultDir tests. It is never written to.
const fakeHome = "/tmp/fake-home"

// agentConfigEnv maps each agent to the environment variable that relocates
// its config directory. Keep it in step with the DefaultDir implementations.
var agentConfigEnv = map[string]string{
	claudeName: "CLAUDE_CONFIG_DIR",
	codexName:  "CODEX_HOME",
	piName:     "PI_CODING_AGENT_DIR",
}

// clearAgentConfigEnv stops a developer or CI runner who has one of these
// variables exported from steering a test that means to exercise the $HOME
// fallback.
func clearAgentConfigEnv(t *testing.T) {
	t.Helper()
	for _, env := range agentConfigEnv {
		t.Setenv(env, "")
	}
}

func TestAgentDefaultDir(t *testing.T) {
	t.Setenv("HOME", fakeHome)
	clearAgentConfigEnv(t)
	for _, tc := range []struct {
		agent, want string
	}{
		{claudeName, filepath.Join(fakeHome, ".claude", "skills", "yat")},
		{codexName, filepath.Join(fakeHome, ".codex", "skills", "yat")},
		{piName, filepath.Join(fakeHome, ".pi", "agent", "skills", "yat")},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			a, err := Lookup(tc.agent)
			if err != nil {
				t.Fatalf("Lookup(%s): %v", tc.agent, err)
			}
			dir, err := a.DefaultDir()
			if err != nil {
				t.Fatalf("DefaultDir: %v", err)
			}
			if dir != tc.want {
				t.Errorf("DefaultDir = %q, want %q", dir, tc.want)
			}
		})
	}
}

// TestAgentDefaultDirHonoursConfigEnv covers the set case: the variable
// replaces the whole home-relative default, and is used exactly as given.
func TestAgentDefaultDirHonoursConfigEnv(t *testing.T) {
	for _, name := range allAgents {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", fakeHome)
			clearAgentConfigEnv(t)
			t.Setenv(agentConfigEnv[name], "/tmp/custom-"+name)
			a, err := Lookup(name)
			if err != nil {
				t.Fatalf("Lookup(%s): %v", name, err)
			}
			dir, err := a.DefaultDir()
			if err != nil {
				t.Fatalf("DefaultDir: %v", err)
			}
			want := filepath.Join("/tmp/custom-"+name, "skills", "yat")
			if dir != want {
				t.Errorf("DefaultDir = %q, want %q", dir, want)
			}
		})
	}
}

// TestAgentDefaultDirTildeMatchesAgent pins each agent's tilde rule. The value
// has to resolve the way that agent resolves it, or the skill lands where the
// agent never looks: Claude Code and Codex use the value verbatim, while Pi
// expands a leading tilde before reading from $PI_CODING_AGENT_DIR.
func TestAgentDefaultDirTildeMatchesAgent(t *testing.T) {
	cases := map[string]string{
		claudeName: filepath.Join("~", "relocated", "skills", "yat"),
		codexName:  filepath.Join("~", "relocated", "skills", "yat"),
		piName:     filepath.Join(fakeHome, "relocated", "skills", "yat"),
	}
	if len(cases) != len(allAgents) {
		t.Fatalf("cases cover %d agents, want %d — add the new agent's tilde rule", len(cases), len(allAgents))
	}
	for _, name := range allAgents {
		t.Run(name, func(t *testing.T) {
			want, ok := cases[name]
			if !ok {
				t.Fatalf("no tilde rule pinned for %s", name)
			}
			t.Setenv("HOME", fakeHome)
			clearAgentConfigEnv(t)
			t.Setenv(agentConfigEnv[name], "~/relocated")
			a, err := Lookup(name)
			if err != nil {
				t.Fatalf("Lookup(%s): %v", name, err)
			}
			dir, err := a.DefaultDir()
			if err != nil {
				t.Fatalf("DefaultDir: %v", err)
			}
			if dir != want {
				t.Errorf("DefaultDir = %q, want %q", dir, want)
			}
		})
	}
}

// TestAgentDefaultDirRelativeValueUsedVerbatim pins the rest of the
// no-rewriting rule: a relative value is passed through untouched for every
// agent, tilde rule or not.
func TestAgentDefaultDirRelativeValueUsedVerbatim(t *testing.T) {
	for _, name := range allAgents {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", fakeHome)
			clearAgentConfigEnv(t)
			t.Setenv(agentConfigEnv[name], "relocated")
			a, err := Lookup(name)
			if err != nil {
				t.Fatalf("Lookup(%s): %v", name, err)
			}
			dir, err := a.DefaultDir()
			if err != nil {
				t.Fatalf("DefaultDir: %v", err)
			}
			want := filepath.Join("relocated", "skills", "yat")
			if dir != want {
				t.Errorf("DefaultDir = %q, want %q", dir, want)
			}
		})
	}
}

// TestAgentDefaultDirNoHome checks the error path rather than the bare
// relative path the old filepath.Join(os.Getenv("HOME"), ...) produced, which
// install would have created under whatever directory the user happened to be
// standing in.
func TestAgentDefaultDirNoHome(t *testing.T) {
	for _, name := range allAgents {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", "")
			clearAgentConfigEnv(t)
			a, err := Lookup(name)
			if err != nil {
				t.Fatalf("Lookup(%s): %v", name, err)
			}
			dir, err := a.DefaultDir()
			if err == nil {
				t.Fatalf("DefaultDir = %q, want an error", dir)
			}
			if !strings.Contains(err.Error(), agentConfigEnv[name]) {
				t.Errorf("error %q does not name $%s", err, agentConfigEnv[name])
			}
		})
	}
}

func TestPiDefaultDirBareTilde(t *testing.T) {
	t.Setenv("HOME", fakeHome)
	t.Setenv(agentConfigEnv[piName], "~")
	if dir, err := (piAgent{}).DefaultDir(); err != nil || dir != filepath.Join(fakeHome, "skills", "yat") {
		t.Errorf("DefaultDir = %q, %v, want the skill under $HOME", dir, err)
	}
}

func TestInstallExistsUninstall(t *testing.T) {
	for _, name := range allAgents {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			a, _ := Lookup(name)

			if Exists(a, dir) {
				t.Error("fresh dir should not report Exists")
			}
			if got := InstalledFiles(a, dir); len(got) != 0 {
				t.Errorf("InstalledFiles on empty dir = %v", got)
			}

			if err := Install(a, dir); err != nil {
				t.Fatalf("Install: %v", err)
			}

			if !Exists(a, dir) {
				t.Error("after Install, Exists should be true")
			}
			got := InstalledFiles(a, dir)
			if len(got) != 1 || got[0] != skillFileName {
				t.Errorf("InstalledFiles = %v, want [SKILL.md]", got)
			}

			// Install is idempotent (overwrites)
			if err := Install(a, dir); err != nil {
				t.Fatalf("re-Install: %v", err)
			}

			if err := Uninstall(a, dir, true); err != nil {
				t.Fatalf("Uninstall: %v", err)
			}
			if Exists(a, dir) {
				t.Error("after Uninstall, Exists should be false")
			}
			// Directory should be removed when empty.
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Errorf("expected dir removed, stat err = %v", err)
			}
		})
	}
}

func TestUninstallLeavesUnrelatedFiles(t *testing.T) {
	for _, name := range allAgents {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			a, _ := Lookup(name)
			if err := Install(a, dir); err != nil {
				t.Fatalf("Install: %v", err)
			}
			extra := filepath.Join(dir, "user-notes.md")
			if err := os.WriteFile(extra, []byte("keep me"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := Uninstall(a, dir, true); err != nil {
				t.Fatalf("Uninstall: %v", err)
			}
			if _, err := os.Stat(extra); err != nil {
				t.Errorf("unrelated file removed: %v", err)
			}
			if _, err := os.Stat(dir); err != nil {
				t.Errorf("dir removed despite unrelated file: %v", err)
			}
		})
	}
}

func keys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestForeignSkillFileLeftAlone guards against a --path pointing at another
// skill's directory: uninstall must not delete its SKILL.md (or the directory),
// and the file must not count as installed.
func TestForeignSkillFileLeftAlone(t *testing.T) {
	a, _ := Lookup(claudeName)
	dir := t.TempDir()
	path := filepath.Join(dir, skillFileName)
	foreign := "---\nname: other\n---\nnot yat\n"
	if err := os.WriteFile(path, []byte(foreign), 0o600); err != nil {
		t.Fatal(err)
	}

	if Exists(a, dir) {
		t.Error("a foreign SKILL.md should not count as installed")
	}
	if got := ForeignFiles(a, dir); len(got) != 1 || got[0] != skillFileName {
		t.Errorf("ForeignFiles = %v, want [SKILL.md]", got)
	}
	if err := Uninstall(a, dir, true); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != foreign {
		t.Errorf("foreign SKILL.md changed or removed: %q, %v", data, err)
	}
}

// TestUninstallKeepsDirUnlessAsked guards a --path directory: removing yat's
// files must not remove the directory, even when nothing else is in it.
func TestUninstallKeepsDirUnlessAsked(t *testing.T) {
	a, _ := Lookup(claudeName)
	dir := t.TempDir()
	if err := Install(a, dir); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if err := Uninstall(a, dir, false); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if Exists(a, dir) {
		t.Error("after Uninstall, Exists should be false")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("dir removed: %v", err)
	}
}

func TestInstallReplacesSymlinkToOwnFile(t *testing.T) {
	a, _ := Lookup(claudeName)
	dir, other := t.TempDir(), t.TempDir()
	target := filepath.Join(other, skillFileName)
	if err := os.WriteFile(target, []byte("---\nname: yat\n---\nold body\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, skillFileName)
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}

	if err := Install(a, dir); err != nil {
		t.Fatalf("Install: %v", err)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("SKILL.md is not a regular file: %v, %v", info, err)
	}
	if data, _ := os.ReadFile(target); string(data) != "---\nname: yat\n---\nold body\n" {
		t.Errorf("link target was written through: %q", data)
	}
}

func TestInstallRefusesOtherSymlinks(t *testing.T) {
	cases := map[string]struct{ content, msg string }{
		"foreign target": {"---\nname: other\n---\nnot yat\n", "symlink to a file yat did not write"},
		"dangling":       {"", "dangling symlink"},
	}
	for label, tc := range cases {
		content := tc.content
		t.Run(label, func(t *testing.T) {
			a, _ := Lookup(claudeName)
			dir, other := t.TempDir(), t.TempDir()
			target := filepath.Join(other, "target.md")
			if content != "" {
				if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(target, filepath.Join(dir, skillFileName)); err != nil {
				t.Fatal(err)
			}

			err := Install(a, dir)
			if err == nil || !strings.Contains(err.Error(), tc.msg) {
				t.Fatalf("Install err = %v, want %q", err, tc.msg)
			}
			data, readErr := os.ReadFile(target)
			if content == "" && !os.IsNotExist(readErr) {
				t.Errorf("dangling target created: %q", data)
			}
			if content != "" && string(data) != content {
				t.Errorf("link target changed: %q", data)
			}
		})
	}
}

// nestedAgent installs a file below a subdirectory, which no registered agent
// does yet but Install supports.
type nestedAgent struct{}

func (nestedAgent) Name() string                { return "nested" }
func (nestedAgent) DefaultDir() (string, error) { return "", nil }
func (nestedAgent) Files() map[string][]byte {
	return map[string][]byte{filepath.Join("sub", skillFileName): []byte(Render())}
}

func TestInstallNestedFile(t *testing.T) {
	dir := t.TempDir()
	if err := Install(nestedAgent{}, dir); err != nil {
		t.Fatalf("Install: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "sub", skillFileName))
	if err != nil || string(data) != Render() {
		t.Errorf("nested file = %q, %v", data, err)
	}
}

// manyFilesAgent installs several files, which no registered agent does yet.
type manyFilesAgent struct{ claudeAgent }

func (manyFilesAgent) Files() map[string][]byte {
	return map[string][]byte{
		"a.md": []byte(Render()), "b.md": []byte(Render()), "c.md": []byte(Render()), "d.md": []byte(Render()),
	}
}

func TestFileListsSortedAndSplitByOwner(t *testing.T) {
	a, dir := manyFilesAgent{}, t.TempDir()

	check := func(installed, foreign []string) {
		t.Helper()
		// Repeated, as the files are in a map, which Go walks in random order.
		for range 200 {
			if got := InstalledFiles(a, dir); !slices.Equal(got, installed) {
				t.Fatalf("InstalledFiles = %q, want %q", got, installed)
			}
			if got := ForeignFiles(a, dir); !slices.Equal(got, foreign) {
				t.Fatalf("ForeignFiles = %q, want %q", got, foreign)
			}
		}
	}

	check(nil, nil)
	if err := Install(a, dir); err != nil {
		t.Fatalf("Install: %v", err)
	}
	check([]string{"a.md", "b.md", "c.md", "d.md"}, nil)

	for _, name := range []string{"b.md", "c.md", "d.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("not yat\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check([]string{"a.md"}, []string{"b.md", "c.md", "d.md"})
}

func TestUninstallReportsFileItCannotRemove(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	if err := Install(claudeAgent{}, dir); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := Uninstall(claudeAgent{}, dir, true); !errors.Is(err, os.ErrPermission) {
		t.Errorf("Uninstall err = %v, want permission denied", err)
	}
}

func TestInstallErrors(t *testing.T) {
	cases := map[string]struct {
		agent Agent
		setup func(t *testing.T, dir string) string // returns the install dir
		want  error
	}{
		"dir under a regular file": {claudeAgent{}, func(t *testing.T, dir string) string {
			blocker := filepath.Join(dir, "file")
			if err := os.WriteFile(blocker, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			return filepath.Join(blocker, "skills", Name)
		}, syscall.ENOTDIR},
		"file subdir is a regular file": {nestedAgent{}, func(t *testing.T, dir string) string {
			if err := os.WriteFile(filepath.Join(dir, "sub"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			return dir
		}, syscall.ENOTDIR},
		"skill file is a directory": {claudeAgent{}, func(t *testing.T, dir string) string {
			if err := os.Mkdir(filepath.Join(dir, skillFileName), 0o750); err != nil {
				t.Fatal(err)
			}
			return dir
		}, syscall.EISDIR},
	}
	for label, tc := range cases {
		t.Run(label, func(t *testing.T) {
			dir := tc.setup(t, t.TempDir())
			if err := Install(tc.agent, dir); !errors.Is(err, tc.want) {
				t.Fatalf("Install err = %v, want %v", err, tc.want)
			}
		})
	}
}
