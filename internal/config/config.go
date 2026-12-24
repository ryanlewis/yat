// Package config handles loading the optional .yat.yaml project config file.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// StatusGroups defines the three semantic status groups used by the dependency graph.
// First entry in each group is the default for transitions.
type StatusGroups struct {
	Done    []string `yaml:"done"`
	Active  []string `yaml:"active"`
	Initial []string `yaml:"initial"`
}

// IsEmpty reports whether all status slices are nil or empty.
func (sg StatusGroups) IsEmpty() bool {
	return len(sg.Done) == 0 && len(sg.Active) == 0 && len(sg.Initial) == 0
}

// IsDone reports whether s belongs to the done group.
func (sg StatusGroups) IsDone(s string) bool { return containsStatus(sg.Done, s) }

// IsActive reports whether s belongs to the active group.
func (sg StatusGroups) IsActive(s string) bool { return containsStatus(sg.Active, s) }

// IsInitial reports whether s belongs to the initial group.
func (sg StatusGroups) IsInitial(s string) bool { return containsStatus(sg.Initial, s) }

func containsStatus(group []string, s string) bool {
	for _, v := range group {
		if v == s {
			return true
		}
	}
	return false
}

// DefaultDone returns the first done status (the default for completion transitions).
func (sg StatusGroups) DefaultDone() string { return sg.Done[0] }

// DefaultActive returns the first active status (the default for start transitions).
func (sg StatusGroups) DefaultActive() string { return sg.Active[0] }

// DefaultInitial returns the first initial status (the default for new items).
func (sg StatusGroups) DefaultInitial() string { return sg.Initial[0] }

// AllValid returns the union of all status groups.
func (sg StatusGroups) AllValid() []string {
	out := make([]string, 0, len(sg.Done)+len(sg.Active)+len(sg.Initial))
	out = append(out, sg.Done...)
	out = append(out, sg.Active...)
	out = append(out, sg.Initial...)
	return out
}

// Config represents the .yat.yaml project configuration.
type Config struct {
	Dir          string            `yaml:"dir"`
	ReadOnly     bool              `yaml:"readonly"`
	Statuses     StatusGroups      `yaml:"statuses"`
	Phases       []string          `yaml:"phases"`
	FieldAliases map[string]string `yaml:"field_aliases"`
}

// DefaultConfigFile is the primary config file name written by `yat init`.
const DefaultConfigFile = ".yat.yaml"

// ConfigNames lists config file variants in priority order. Local overrides
// are checked first so that per-machine settings (potentially gitignored)
// take precedence over shared project config.
var ConfigNames = []string{".yat.local.yaml", ".yat.local.yml", DefaultConfigFile, ".yat.yml"}

// Load searches for a yat config file starting from the current directory and
// walking up to the filesystem root. At each level it checks .yat.local.yaml,
// .yat.local.yml, .yat.yaml, and .yat.yml in that order. If no config file is
// found, it returns a zero Config and no error.
func Load() (Config, error) {
	return LoadWithFallback("")
}

// LoadWithFallback searches for config from the current directory first,
// then merges in config found near the items directory. This allows a
// project config (setting dir) and a spec-level config (setting statuses,
// phases, etc.) to coexist. The CWD config takes precedence for fields
// that both configs set. If fallbackDir is non-empty it is used as the
// secondary search location; otherwise the primary config's Dir field is
// used.
func LoadWithFallback(fallbackDir string) (Config, error) {
	dir, err := os.Getwd()
	if err != nil {
		return Config{}, err
	}

	primary, primaryPath, err := loadWalk(dir)
	if err != nil {
		return Config{}, err
	}

	// Determine where to search for a secondary config.
	// CLI --dir flag takes precedence; otherwise use dir from primary config.
	secondaryDir := fallbackDir
	if secondaryDir == "" {
		secondaryDir = primary.Dir
	}

	var secondaryPath string

	if secondaryDir != "" {
		var secondary Config

		secondary, secondaryPath, err = loadWalk(secondaryDir)
		if err != nil {
			return Config{}, err
		}

		if secondaryPath != "" {
			primary.MergeFrom(&secondary)
		}
	}

	primary.Defaults()

	if err := primary.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid config %s: %w", describeSources(primaryPath, secondaryPath), err)
	}

	return primary, nil
}

// describeSources names the files a merged config came from. Validation runs
// on the merged result, so a bad value can come from either file and the
// error names both.
func describeSources(primaryPath, secondaryPath string) string {
	switch {
	case primaryPath != "" && secondaryPath != "" && !sameFile(primaryPath, secondaryPath):
		return primaryPath + " (merged with " + secondaryPath + ")"
	case primaryPath != "":
		return primaryPath
	default:
		return secondaryPath
	}
}

// sameFile reports whether both paths name the same file. A relative dir in
// the config makes the secondary search find the primary file again.
func sameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)

	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// loadWalk searches for a config file starting from startDir and walking up
// to the filesystem root. It returns the path of the file it loaded, or an
// empty path if there was none.
func loadWalk(startDir string) (Config, string, error) {
	dir := startDir

	for {
		cfg, path, err := tryLoadFromDir(dir)
		if err != nil {
			return Config{}, "", err
		}

		if path != "" {
			// A relative dir is relative to the config file, not to where the
			// search started. Left as is when they match, so paths stay short.
			if dir != startDir && cfg.Dir != "" && !filepath.IsAbs(cfg.Dir) {
				cfg.Dir = filepath.Join(dir, cfg.Dir)
			}

			return cfg, path, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}

		dir = parent
	}

	return Config{}, "", nil
}

// tryLoadFromDir tries each config file name in the given directory.
// Returns the parsed config and the file's path, or a zero Config and an empty
// path if none was found.
func tryLoadFromDir(dir string) (Config, string, error) {
	for _, name := range ConfigNames {
		path := filepath.Join(dir, name)

		data, readErr := os.ReadFile(path)
		if readErr != nil {
			if errors.Is(readErr, fs.ErrNotExist) {
				continue
			}

			// The PathError already holds the path.
			return Config{}, "", fmt.Errorf("reading config: %w", readErr)
		}

		var cfg Config
		if err := unmarshalConfig(data, &cfg); err != nil {
			return Config{}, "", fmt.Errorf("parsing config %s: %w", path, err)
		}

		expanded, expandErr := ExpandTilde(cfg.Dir)
		if expandErr != nil {
			return Config{}, "", fmt.Errorf("config %s: %w", path, expandErr)
		}

		cfg.Dir = expanded

		return cfg, path, nil
	}

	return Config{}, "", nil
}

// unmarshalConfig decodes data into cfg, and returns a panic from yaml.v3 as an
// error: it panics on a list or mapping used as a key next to a merge key (<<).
func unmarshalConfig(data []byte, cfg *Config) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("yaml: %v (is a list or mapping used as a key?)", r)
		}
	}()

	return yaml.Unmarshal(data, cfg)
}

// canonicalFields is the set of field names that can appear as alias keys.
var canonicalFields = map[string]bool{
	"id": true, "title": true, "type": true, "priority": true,
	"points": true, "dependencies": true, "status": true, "phase": true,
}

// Defaults fills each status group the config omits, or leaves empty, with that
// group's built-in defaults. Groups the config sets are kept as written.
func (c *Config) Defaults() {
	used := c.Statuses.AllValid()

	c.Statuses = StatusGroups{
		Done:    groupOrDefaults(c.Statuses.Done, used, "done", "complete", "completed", "closed"),
		Active:  groupOrDefaults(c.Statuses.Active, used, "in-progress", "active", "started"),
		Initial: groupOrDefaults(c.Statuses.Initial, used, "todo", "draft", "backlog", "new"),
	}
}

// groupOrDefaults returns group, or the defaults not in used if group is empty.
// If used holds every default it returns them all, so Validate reports the clash
// and the group is never empty.
func groupOrDefaults(group, used []string, defaults ...string) []string {
	if len(group) > 0 {
		return group
	}

	free := make([]string, 0, len(defaults))
	for _, s := range defaults {
		if !containsStatus(used, s) {
			free = append(free, s)
		}
	}

	if len(free) == 0 {
		return defaults
	}

	return free
}

// Validate checks that the config is self-consistent.
func (c *Config) Validate() error {
	// Check no status appears in multiple groups.
	seen := make(map[string]string)
	for _, pair := range []struct {
		group string
		vals  []string
	}{
		{"done", c.Statuses.Done},
		{"active", c.Statuses.Active},
		{"initial", c.Statuses.Initial},
	} {
		for _, s := range pair.vals {
			if prev, ok := seen[s]; ok {
				return fmt.Errorf("status %q appears in both %s and %s groups", s, prev, pair.group)
			}
			seen[s] = pair.group
		}
	}

	// Check alias keys are known canonical fields. Sorted, so the error reported
	// is the same every run.
	aliasTargets := make(map[string]string) // alias value → canonical key
	for _, canonical := range slices.Sorted(maps.Keys(c.FieldAliases)) {
		alias := c.FieldAliases[canonical]
		if !canonicalFields[canonical] {
			return fmt.Errorf("field_aliases key %q is not a known field", canonical)
		}
		if prev, ok := aliasTargets[alias]; ok {
			return fmt.Errorf("alias %q is used for both %q and %q", alias, prev, canonical)
		}
		aliasTargets[alias] = canonical
	}

	return nil
}

// MergeFrom fills zero-valued fields in c from other.
// ReadOnly uses OR semantics: true if either config sets it.
// Statuses are merged per group: c keeps each group it sets.
// FieldAliases are merged per-key with c taking precedence.
func (c *Config) MergeFrom(other *Config) {
	if c.Dir == "" {
		c.Dir = other.Dir
	}

	c.ReadOnly = c.ReadOnly || other.ReadOnly

	if len(c.Statuses.Done) == 0 {
		c.Statuses.Done = other.Statuses.Done
	}

	if len(c.Statuses.Active) == 0 {
		c.Statuses.Active = other.Statuses.Active
	}

	if len(c.Statuses.Initial) == 0 {
		c.Statuses.Initial = other.Statuses.Initial
	}

	if c.Phases == nil {
		c.Phases = other.Phases
	}

	if len(other.FieldAliases) > 0 {
		if c.FieldAliases == nil {
			c.FieldAliases = make(map[string]string)
		}

		for k, v := range other.FieldAliases {
			if _, exists := c.FieldAliases[k]; !exists {
				c.FieldAliases[k] = v
			}
		}
	}
}

func ExpandTilde(path string) (string, error) {
	// Only "~" and "~/..." mean the current user's home; "~bob" is left as is.
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("expanding ~: %w", err)
	}

	return filepath.Join(home, path[1:]), nil
}
