package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ryanlewis/yat/internal/item"
)

const testItemID = "TK-001"

// TestMain builds the yat binary once before all e2e tests.
func TestMain(m *testing.M) {
	// The child of TestParse_ExitAfterParse exits inside its test, which would
	// leave a binary behind, and does not run one.
	if os.Getenv(exitAfterParseEnv) == "1" {
		os.Exit(m.Run())
	}

	os.Exit(runWithBinary(m))
}

// runWithBinary builds yat into a temp folder of its own, so two test runs in
// one checkout never share a binary, runs the tests and removes the folder.
//
// When YAT_E2E_COVERDIR is set, the binary is built with coverage
// instrumentation and every run writes its counters there (via GOCOVERDIR),
// so `make test` can count main.go, which only the e2e tests exercise.
func runWithBinary(m *testing.M) int {
	// GOTMPDIR, when set, names a folder that allows running programs; the
	// default temp folder may not.
	binDir, err := os.MkdirTemp(os.Getenv("GOTMPDIR"), "yat-e2e-")
	if err != nil {
		panic("failed to create a folder for the yat binary: " + err.Error())
	}
	defer os.RemoveAll(binDir)

	// The tests run yat from other folders, so a relative path would not do.
	if binDir, err = filepath.Abs(binDir); err != nil {
		panic("failed to resolve the folder for the yat binary: " + err.Error())
	}

	// Given a folder, go build picks the name: yat, or yat.exe on Windows.
	build := []string{"build", "-o", binDir}
	if dir := os.Getenv("YAT_E2E_COVERDIR"); dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			panic("failed to resolve YAT_E2E_COVERDIR: " + err.Error())
		}
		if err := os.MkdirAll(abs, 0o755); err != nil {
			panic("failed to create YAT_E2E_COVERDIR: " + err.Error())
		}
		// Subprocesses inherit the environment, so this reaches every run.
		os.Setenv("GOCOVERDIR", abs)
		build = append(build, "-cover", "-covermode=atomic", "-coverpkg=./...")
	}
	if out, err := exec.Command("go", append(build, ".")...).CombinedOutput(); err != nil {
		panic("failed to build yat binary: " + err.Error() + "\n" + string(out))
	}
	// On Windows, exec finds yat.exe under this name.
	yatBinPath = filepath.Join(binDir, "yat")

	return m.Run()
}

var yatBinPath string

func yatBin() string {
	return yatBinPath
}

// run executes yat with the given args and returns stdout, stderr, and exit code.
func run(t *testing.T, dir string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()

	cmd := exec.Command(yatBin(), args...)
	cmd.Dir = dir

	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	err := cmd.Run()
	exitCode = 0

	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			t.Fatalf("failed to run yat: %v", err)
		}
	}

	return outBuf.String(), errBuf.String(), exitCode
}

// writeItem creates a .md item file in the given directory.
func writeItem(t *testing.T, dir, filename, content string) {
	t.Helper()

	parent := filepath.Dir(filepath.Join(dir, filename))
	os.MkdirAll(parent, 0o755)

	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", filename, err)
	}
}

// setupProject creates a temp dir with a standard set of items.
func setupProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	items := filepath.Join(dir, "spec")
	os.MkdirAll(items, 0o755)

	writeItem(t, items, "tk-001.md", `---
id: TK-001
title: "Set up CI"
type: Task
priority: Critical
points: 2
dependencies: []
status: todo
phase: "1"
---

## Acceptance Criteria
- CI runs on every push
`)

	writeItem(t, items, "tk-002.md", `---
id: TK-002
title: "Add linting"
type: Task
priority: High
points: 3
dependencies: [TK-001]
status: todo
phase: "1"
---

## Details
Configure golangci-lint.
`)

	writeItem(t, items, "st-001.md", `---
id: ST-001
title: "User auth"
type: Story
priority: Critical
points: 8
dependencies: [TK-001, TK-002]
status: todo
phase: "2"
---

Implement basic auth flow.
`)

	return dir
}

// --- Help and flags ---

func TestE2E_Help(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	stdout, _, code := run(t, dir, "--help")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	for _, want := range []string{"yat", "ready", "next", "show", "start", "complete", "blocked", "status", "graph"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help missing %q", want)
		}
	}
	if !strings.Contains(stdout, "yat: ignore") {
		t.Error("help should mention yat: ignore directive")
	}
}

func TestE2E_NoArgs_NoProject(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	stdout, stderr, code := run(t, dir)
	if code != 0 {
		t.Errorf("expected exit 0 for no subcommand, got %d", code)
	}
	if !strings.Contains(stdout, "yat init") {
		t.Errorf("expected hint to run yat init on stdout, got:\n%s", stdout)
	}
	if stderr != "" {
		t.Errorf("expected empty stderr, got: %s", stderr)
	}
}

func TestE2E_NoArgs_NoProject_JSON(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	stdout, _, code := run(t, dir, "--json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if result["project_found"] != false {
		t.Errorf("project_found = %v, want false", result["project_found"])
	}
}

func TestE2E_NoArgs_ConfiguredDirMissing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".yat.yaml"), []byte("dir: items-typo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := run(t, dir)
	if code == 0 {
		t.Fatal("expected non-zero exit when the configured items dir is missing")
	}
	if !strings.Contains(stderr, "items-typo") {
		t.Errorf("expected error naming the dir, got: %s", stderr)
	}
}

func TestE2E_NoArgs_Dashboard(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, stderr, code := run(t, dir)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}
	for _, want := range []string{"yat · spec/", "Up next (ready):", testItemID} {
		if !strings.Contains(stdout, want) {
			t.Errorf("dashboard missing %q, got:\n%s", want, stdout)
		}
	}
}

func TestE2E_NoArgs_Dashboard_JSON(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "--json")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if result["project_found"] != true {
		t.Errorf("project_found = %v, want true", result["project_found"])
	}
	if _, ok := result["counts"]; !ok {
		t.Error("expected counts in JSON output")
	}
}

func TestE2E_UnknownCommand(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_, _, code := run(t, dir, "bogus")
	if code == 0 {
		t.Error("expected non-zero exit for unknown command")
	}
}

// --- Status command ---

func TestE2E_Status_Text(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "status")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stdout, "3 items") {
		t.Errorf("expected '3 items', got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "initial:") {
		t.Errorf("expected 'initial:' in output, got:\n%s", stdout)
	}
}

func TestE2E_Status_JSON(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "status", "--json")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}

	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if result["total_items"].(float64) != 3 {
		t.Errorf("total_items = %v, want 3", result["total_items"])
	}
}

// --- Ready command ---

func TestE2E_Ready_Text(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "ready")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	// Only TK-001 has no deps
	if !strings.Contains(stdout, testItemID) {
		t.Errorf("expected TK-001 in ready, got:\n%s", stdout)
	}
	if strings.Contains(stdout, "TK-002") || strings.Contains(stdout, "ST-001") {
		t.Errorf("blocked items should not appear in ready, got:\n%s", stdout)
	}
}

func TestE2E_Ready_JSON(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "ready", "-j")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}

	var result []map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 ready item, got %d", len(result))
	}
	if result[0]["id"] != testItemID {
		t.Errorf("id = %v, want TK-001", result[0]["id"])
	}
}

func TestE2E_Ready_EmptyDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	items := filepath.Join(dir, "spec")
	os.MkdirAll(items, 0o755)

	stdout, _, code := run(t, dir, "ready")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stdout, "No items are ready") {
		t.Errorf("expected empty message, got:\n%s", stdout)
	}
}

func TestE2E_Ready_AllFlag(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	items := filepath.Join(dir, "spec")
	os.MkdirAll(items, 0o755)

	writeItem(t, items, "a.md", "---\nid: A\ntitle: \"Todo item\"\nstatus: todo\n---\n")
	writeItem(t, items, "b.md", "---\nid: B\ntitle: \"Active item\"\nstatus: in-progress\n---\n")

	// Without --all: only todo items
	stdout, _, code := run(t, dir, "ready")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stdout, "A") {
		t.Errorf("expected A in ready output, got:\n%s", stdout)
	}
	if strings.Contains(stdout, "B") {
		t.Errorf("expected B excluded from ready output, got:\n%s", stdout)
	}

	// With --all: includes in-progress items
	stdout, _, code = run(t, dir, "ready", "--all")
	if code != 0 {
		t.Fatalf("ready --all exit code = %d", code)
	}
	if !strings.Contains(stdout, "A") || !strings.Contains(stdout, "B") {
		t.Errorf("expected both A and B in ready --all output, got:\n%s", stdout)
	}

	// Short flag -a also works
	stdout, _, code = run(t, dir, "ready", "-a")
	if code != 0 {
		t.Fatalf("ready -a exit code = %d", code)
	}
	if !strings.Contains(stdout, "B") {
		t.Errorf("expected B in ready -a output, got:\n%s", stdout)
	}
}

func TestE2E_Ready_AllFlag_JSON(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	items := filepath.Join(dir, "spec")
	os.MkdirAll(items, 0o755)

	writeItem(t, items, "a.md", "---\nid: A\ntitle: \"Todo\"\nstatus: todo\n---\n")
	writeItem(t, items, "b.md", "---\nid: B\ntitle: \"Active\"\nstatus: in-progress\n---\n")

	stdout, _, code := run(t, dir, "ready", "--all", "-j")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}

	var result []map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 items, got %d", len(result))
	}

	// Verify status field is present and distinguishes items
	statuses := map[string]string{}
	for _, r := range result {
		statuses[r["id"].(string)] = r["status"].(string)
	}
	if statuses["A"] != "todo" {
		t.Errorf("A status = %q, want todo", statuses["A"])
	}
	if statuses["B"] != "in-progress" {
		t.Errorf("B status = %q, want in-progress", statuses["B"])
	}
}

// --- Next command ---

func TestE2E_Next_Text(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "next")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stdout, testItemID) {
		t.Errorf("expected TK-001, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "Acceptance Criteria") {
		t.Errorf("expected body content, got:\n%s", stdout)
	}
}

func TestE2E_Next_JSON(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "next", "--json")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}

	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if result["id"] != testItemID {
		t.Errorf("id = %v, want TK-001", result["id"])
	}
}

// --- Show command ---

func TestE2E_Show_Text(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "show", "TK-002")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stdout, "TK-002") || !strings.Contains(stdout, "Add linting") {
		t.Errorf("expected item details, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, testItemID) {
		t.Errorf("expected dependency TK-001 listed, got:\n%s", stdout)
	}
}

func TestE2E_Show_JSON(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "show", "ST-001", "--json")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}

	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if result["id"] != "ST-001" {
		t.Errorf("id = %v, want ST-001", result["id"])
	}
	deps := result["dependencies"].([]any)
	if len(deps) != 2 {
		t.Errorf("dependencies = %v, want 2 items", deps)
	}
}

func TestE2E_Show_NotFound(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	_, stderr, code := run(t, dir, "show", "GHOST")
	if code == 0 {
		t.Fatal("expected non-zero exit for unknown ID")
	}
	if !strings.Contains(stderr, "GHOST") {
		t.Errorf("expected ID in error, got: %s", stderr)
	}
}

// --- Blocked command ---

func TestE2E_Blocked_Text(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "blocked")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stdout, "TK-002") {
		t.Errorf("expected TK-002 blocked, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "ST-001") {
		t.Errorf("expected ST-001 blocked, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, testItemID) {
		t.Errorf("expected 'waiting on TK-001', got:\n%s", stdout)
	}
}

func TestE2E_Blocked_JSON(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "blocked", "--json")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}

	var result []map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 blocked, got %d", len(result))
	}
}

// --- Graph command ---

func TestE2E_Graph_Text(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "graph")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stdout, "Layer 0") {
		t.Errorf("expected 'Layer 0', got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "→") {
		t.Errorf("expected edges, got:\n%s", stdout)
	}
}

func TestE2E_Graph_JSON(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "graph", "--json")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}

	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	layers := result["layers"].([]any)
	if len(layers) < 2 {
		t.Errorf("expected at least 2 layers, got %d", len(layers))
	}
	edges := result["edges"].([]any)
	if len(edges) == 0 {
		t.Error("expected edges")
	}
}

// --- Start command ---

func TestE2E_Start_Text(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "start", testItemID)
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stdout, "Started TK-001") {
		t.Errorf("expected 'Started TK-001', got:\n%s", stdout)
	}

	// Verify file was updated
	data, err := os.ReadFile(filepath.Join(dir, "spec", "tk-001.md"))
	if err != nil {
		t.Fatalf("reading item file: %v", err)
	}
	if !strings.Contains(string(data), "status: in-progress") {
		t.Error("file not updated to in-progress")
	}
}

func TestE2E_Start_JSON(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "start", testItemID, "--json")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}

	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if result["id"] != testItemID {
		t.Errorf("id = %v, want TK-001", result["id"])
	}
}

func TestE2E_Start_Blocked(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	_, stderr, code := run(t, dir, "start", "TK-002")
	if code == 0 {
		t.Fatal("expected non-zero exit for blocked item")
	}
	if !strings.Contains(stderr, "blocked") {
		t.Errorf("expected 'blocked' in error, got: %s", stderr)
	}
}

func TestE2E_Start_NotFound(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	_, stderr, code := run(t, dir, "start", "GHOST")
	if code == 0 {
		t.Fatal("expected non-zero exit for unknown ID")
	}
	if !strings.Contains(stderr, "GHOST") {
		t.Errorf("expected ID in error, got: %s", stderr)
	}
}

// --- Complete command ---

func TestE2E_Complete_Text(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "complete", testItemID)
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stdout, "Completed TK-001") {
		t.Errorf("expected 'Completed TK-001', got:\n%s", stdout)
	}
	// TK-002 should now be unblocked (only dep was TK-001)
	if !strings.Contains(stdout, "TK-002") {
		t.Errorf("expected TK-002 in unblocked, got:\n%s", stdout)
	}

	// Verify file was updated
	data, err := os.ReadFile(filepath.Join(dir, "spec", "tk-001.md"))
	if err != nil {
		t.Fatalf("reading item file: %v", err)
	}
	if !strings.Contains(string(data), "status: done") {
		t.Error("file not updated to done")
	}
}

func TestE2E_Complete_JSON(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "complete", testItemID, "--json")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}

	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if result["id"] != testItemID {
		t.Errorf("id = %v, want TK-001", result["id"])
	}
	unblocked := result["unblocked"].([]any)
	if len(unblocked) != 1 {
		t.Errorf("unblocked = %v, want 1 item", unblocked)
	}
}

func TestE2E_Complete_AlreadyDone(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	// Complete TK-001 first
	run(t, dir, "complete", testItemID)
	// Try again
	_, stderr, code := run(t, dir, "complete", testItemID)
	if code == 0 {
		t.Fatal("expected non-zero exit for already-done item")
	}
	if !strings.Contains(stderr, "already done") {
		t.Errorf("expected 'already done' in error, got: %s", stderr)
	}
}

func TestE2E_Complete_StillBlocked(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "complete", testItemID)
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	// ST-001 depends on TK-001 (now done) and TK-002 (still todo) → still blocked
	if !strings.Contains(stdout, "Still blocked") {
		t.Errorf("expected 'Still blocked' section, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "ST-001") {
		t.Errorf("expected ST-001 in still-blocked, got:\n%s", stdout)
	}
}

// --- Workflow: start then complete ---

func TestE2E_Workflow_StartThenComplete(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)

	// Start TK-001
	stdout, _, code := run(t, dir, "start", testItemID)
	if code != 0 {
		t.Fatalf("start exit code = %d", code)
	}
	if !strings.Contains(stdout, "Started TK-001") {
		t.Error("expected 'Started TK-001'")
	}

	// Status should show in-progress
	stdout, _, _ = run(t, dir, "status", "--json")
	var status map[string]any
	if err := json.Unmarshal([]byte(stdout), &status); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	byStatus := status["by_status"].(map[string]any)
	active := byStatus["active"].(map[string]any)
	if active["count"].(float64) != 1 {
		t.Errorf("active count = %v, want 1", active["count"])
	}

	// Complete TK-001
	stdout, _, code = run(t, dir, "complete", testItemID)
	if code != 0 {
		t.Fatalf("complete exit code = %d", code)
	}
	if !strings.Contains(stdout, "Completed TK-001") {
		t.Error("expected 'Completed TK-001'")
	}

	// TK-002 should now be ready
	stdout, _, _ = run(t, dir, "ready", "--json")
	var ready []map[string]any
	if err := json.Unmarshal([]byte(stdout), &ready); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if len(ready) != 1 || ready[0]["id"] != "TK-002" {
		t.Errorf("expected TK-002 ready, got: %v", ready)
	}
}

// --- Full workflow: complete everything ---

func TestE2E_Workflow_CompleteAll(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)

	// Complete TK-001 → TK-002 unblocked
	run(t, dir, "complete", testItemID)
	// Complete TK-002 → ST-001 unblocked
	run(t, dir, "complete", "TK-002")
	// Complete ST-001
	run(t, dir, "complete", "ST-001")

	// Everything done, nothing ready or blocked
	stdout, _, _ := run(t, dir, "ready")
	if !strings.Contains(stdout, "No items are ready") {
		t.Errorf("expected no ready items, got:\n%s", stdout)
	}

	stdout, _, _ = run(t, dir, "blocked")
	if !strings.Contains(stdout, "No items are blocked") {
		t.Errorf("expected no blocked items, got:\n%s", stdout)
	}

	stdout, _, _ = run(t, dir, "status", "--json")
	var status map[string]any
	if err := json.Unmarshal([]byte(stdout), &status); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	byStatus2 := status["by_status"].(map[string]any)
	doneGroup := byStatus2["done"].(map[string]any)
	if doneGroup["count"].(float64) != 3 {
		t.Errorf("done count = %v, want 3", doneGroup["count"])
	}
}

// --- --dir flag ---

func TestE2E_DirFlag(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	custom := filepath.Join(dir, "custom-items")
	os.MkdirAll(custom, 0o755)

	writeItem(t, custom, "item.md", "---\nid: X-001\ntitle: \"Custom dir item\"\nstatus: todo\n---\n")

	stdout, _, code := run(t, dir, "--dir", custom, "ready")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stdout, "X-001") {
		t.Errorf("expected X-001, got:\n%s", stdout)
	}
}

func TestE2E_DirFlag_Nonexistent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_, stderr, code := run(t, dir, "--dir", "/nonexistent/path", "status")
	if code == 0 {
		t.Fatal("expected non-zero exit for nonexistent dir")
	}
	if !strings.Contains(stderr, "error") {
		t.Errorf("expected error in stderr, got: %s", stderr)
	}
}

func TestE2E_YAT_DIR_Env(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	custom := filepath.Join(dir, "env-items")
	os.MkdirAll(custom, 0o755)

	writeItem(t, custom, "item.md", "---\nid: ENV-001\ntitle: \"Env dir item\"\nstatus: todo\n---\n")

	cmd := exec.Command(yatBin(), "ready")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "YAT_DIR="+custom)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("yat failed: %v", err)
	}
	if !strings.Contains(string(out), "ENV-001") {
		t.Errorf("expected ENV-001, got:\n%s", string(out))
	}
}

// --- Error cases ---

func TestE2E_DuplicateIDs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	items := filepath.Join(dir, "spec")
	os.MkdirAll(items, 0o755)

	writeItem(t, items, "a.md", "---\nid: DUP\ntitle: \"First\"\nstatus: todo\n---\n")
	writeItem(t, items, "b.md", "---\nid: DUP\ntitle: \"Second\"\nstatus: todo\n---\n")

	_, stderr, code := run(t, dir, "status")
	if code == 0 {
		t.Fatal("expected non-zero exit for duplicate IDs")
	}
	if !strings.Contains(stderr, "duplicate") {
		t.Errorf("expected 'duplicate' in error, got: %s", stderr)
	}
}

func TestE2E_CyclicDeps(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	items := filepath.Join(dir, "spec")
	os.MkdirAll(items, 0o755)

	writeItem(t, items, "a.md", "---\nid: A\ntitle: \"A\"\nstatus: todo\ndependencies: [B]\n---\n")
	writeItem(t, items, "b.md", "---\nid: B\ntitle: \"B\"\nstatus: todo\ndependencies: [A]\n---\n")

	_, stderr, code := run(t, dir, "status")
	if code == 0 {
		t.Fatal("expected non-zero exit for cycle")
	}
	if !strings.Contains(stderr, "cycle") {
		t.Errorf("expected 'cycle' in error, got: %s", stderr)
	}
}

func TestE2E_InvalidStatus(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	items := filepath.Join(dir, "spec")
	os.MkdirAll(items, 0o755)

	writeItem(t, items, "bad.md", "---\nid: BAD\ntitle: \"Bad\"\nstatus: banana\n---\n")

	_, stderr, code := run(t, dir, "status")
	if code == 0 {
		t.Fatal("expected non-zero exit for invalid status")
	}
	if !strings.Contains(stderr, "banana") {
		t.Errorf("expected 'banana' in error, got: %s", stderr)
	}
}

// yaml.v3 panics on this frontmatter; yat must report it like other invalid YAML.
func TestE2E_FrontmatterThatPanicsYAML(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	items := filepath.Join(dir, "spec")
	os.MkdirAll(items, 0o755)

	writeItem(t, items, "bad.md", "---\nid: BAD\n? [a]\n: b\n<<: {x: 1}\n---\n")

	_, stderr, code := run(t, dir, "status")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.HasPrefix(stderr, "error: ") || !strings.Contains(stderr, "bad.md: yaml: ") {
		t.Errorf("stderr should be one error naming bad.md, got: %s", stderr)
	}
	if strings.Contains(stderr, "goroutine") {
		t.Errorf("stderr holds a stack trace: %s", stderr)
	}
}

func TestE2E_UnknownDependency(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	items := filepath.Join(dir, "spec")
	os.MkdirAll(items, 0o755)

	writeItem(t, items, "a.md", "---\nid: A\ntitle: \"A\"\nstatus: todo\ndependencies: [GHOST]\n---\n")

	_, stderr, code := run(t, dir, "status")
	if code == 0 {
		t.Fatal("expected non-zero exit for unknown dep")
	}
	if !strings.Contains(stderr, "GHOST") {
		t.Errorf("expected 'GHOST' in error, got: %s", stderr)
	}
}

// --- Noise files are ignored ---

func TestE2E_NoiseFilesIgnored(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	items := filepath.Join(dir, "spec")

	// Add noise files
	writeItem(t, items, "notes.md", "# Just notes\nNo frontmatter.\n")
	writeItem(t, items, "design.md", "---\ntitle: \"Design doc\"\nauthor: \"Someone\"\n---\nNot an item.\n")
	writeItem(t, items, "ignored.md", "---\nid: SKIP-001\nstatus: todo\nyat: ignore\n---\n")
	writeItem(t, items, "data.txt", "id: SNEAKY\nstatus: todo\n")

	stdout, _, code := run(t, dir, "status", "--json")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}

	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if result["total_items"].(float64) != 3 {
		t.Errorf("total_items = %v, want 3 (noise should be ignored)", result["total_items"])
	}
}

// --- ErrMissingID files are silently skipped ---

func TestE2E_MissingIDWarning(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	items := filepath.Join(dir, "spec")
	os.MkdirAll(items, 0o755)

	writeItem(t, items, "valid.md", "---\nid: OK-001\nstatus: todo\n---\n")
	writeItem(t, items, "missing-id.md", "---\ntype: Task\nstatus: todo\n---\n")

	stdout, stderr, code := run(t, dir, "status")
	if code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}
	// Missing-ID files should be silently skipped — no warning on stderr
	if stderr != "" {
		t.Errorf("expected no stderr output, got: %q", stderr)
	}
	// Stdout should still work
	if !strings.Contains(stdout, "1 item:") {
		t.Errorf("expected '1 item:' in stdout, got:\n%s", stdout)
	}
}

// --- Short flag -j ---

func TestE2E_ShortJSONFlag(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	stdout, _, code := run(t, dir, "status", "-j")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}

	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON with -j flag: %v", err)
	}
}

// An agent's subprocess may leave stdin open; --body "" must not wait on it.
func TestE2E_Add_EmptyBodyIgnoresOpenStdin(t *testing.T) {
	dir := setupProject(t)

	cmd := exec.Command(yatBin(), "add", "From an agent", "--type", "task", "--body", "", "--json")
	cmd.Dir = dir

	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()

	var out strings.Builder
	cmd.Stdout = &out

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("yat add: %v", err)
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("yat add --body \"\" waited on stdin")
	}

	var got struct {
		ID, Type, Body string
	}
	if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}

	if got.ID != "TK-003" || got.Type != "Task" || got.Body != "" {
		t.Errorf("got %+v, want TK-003, type Task, empty body", got)
	}
}

// start, complete and add wait for the items directory's lock before they
// load, so they see what was written while they waited. Read-only commands do
// not wait.
func TestE2E_WritersLoadUnderLock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   []string
		change string // written to spec/ while the lock is held
		want   string // in the output once the lock is released
	}{
		{[]string{"start", testItemID}, "tk-001.md", "already done"},
		{[]string{"complete", testItemID}, "tk-001.md", "already done"},
		{[]string{"add", "New", "--type", "task", "--json"}, "tk-005.md", `"id": "TK-006"`},
	}

	for _, tt := range tests {
		t.Run(tt.args[0], func(t *testing.T) {
			t.Parallel()
			dir := setupProject(t)
			items := filepath.Join(dir, "spec")

			lock, err := item.LockDir(items)
			if err != nil {
				t.Fatal(err)
			}

			unlock := sync.OnceFunc(lock)
			defer unlock()

			start := time.Now()
			if _, stderr, code := run(t, dir, "list"); code != 0 || time.Since(start) > 5*time.Second {
				t.Fatalf("list exit %d after %v: %s", code, time.Since(start), stderr)
			}

			cmd := exec.Command(yatBin(), tt.args...)
			cmd.Dir = dir

			var out strings.Builder
			cmd.Stdout = &out
			cmd.Stderr = &out

			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}

			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()

			select {
			case err := <-done:
				t.Fatalf("%s ran while the lock was held: %v, %s", tt.args[0], err, out.String())
			case <-time.After(200 * time.Millisecond):
			}

			id := strings.ToUpper(strings.TrimSuffix(tt.change, ".md"))
			writeItem(t, items, tt.change, "---\nid: "+id+"\ntype: Task\nstatus: done\n---\n")
			unlock()

			<-done

			if !strings.Contains(out.String(), tt.want) {
				t.Errorf("%s output %q, want %q", tt.args[0], out.String(), tt.want)
			}
		})
	}
}

// add reads a piped body before it waits for the lock, so a slow pipe does not
// hold the lock up.
func TestE2E_Add_ReadsBodyBeforeLock(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)

	unlock, err := item.LockDir(filepath.Join(dir, "spec"))
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(yatBin(), "add", "Piped", "--type", "task", "--json")
	cmd.Dir = dir

	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	cmd.Stdout = &out

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	// More than a pipe buffer holds, so the write ends only once yat reads it.
	body := strings.Repeat("x", 1<<20) + "\n"

	written := make(chan error, 1)
	go func() {
		_, err := stdin.Write([]byte(body))
		_ = stdin.Close()
		written <- err
	}()

	select {
	case err := <-written:
		if err != nil {
			t.Errorf("writing body: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("add did not read stdin while another held the lock")
	}

	unlock()

	if err := cmd.Wait(); err != nil {
		t.Fatalf("yat add: %v", err)
	}

	var got struct{ Body string }
	if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if got.Body != body {
		t.Errorf("body is %d bytes, want %d", len(got.Body), len(body))
	}
}

// start, complete and add load the items once, so each warning is printed once.
func TestE2E_WritersWarnOnce(t *testing.T) {
	t.Parallel()
	dir := setupProject(t)
	writeItem(t, filepath.Join(dir, "spec"), "list.md", "---\n- a\n---\n")

	for _, args := range [][]string{{"start", testItemID}, {"complete", testItemID}, {"add", "New", "--type", "task"}} {
		_, stderr, code := run(t, dir, args...)
		if code != 0 || strings.Count(stderr, "warning:") != 1 {
			t.Errorf("%v: exit %d, stderr %q, want one warning", args, code, stderr)
		}
	}
}
