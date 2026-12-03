package runbooks

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lukaszgard/den/internal/config"
	"github.com/lukaszgard/den/internal/runbook"
)

// Every column runbooks.columns can name has a cell, and the table has no
// column den.yaml cannot name.
func TestEveryColumnCanBeNamed(t *testing.T) {
	keys := slices.Sorted(maps.Keys(columns))
	if want := slices.Sorted(slices.Values(config.RunbookColumns)); !slices.Equal(keys, want) {
		t.Errorf("columns = %q, config.RunbookColumns = %q", keys, want)
	}
}

// SOURCE, PARAMS and LOCATION say where a runbook comes from, what it asks
// for and where it lives; – when there is nothing to say.
func TestTheExtraCells(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	remote := filepath.Join(home, ".local", "share", "den", "sources", "platform-ops", "rds-status")
	for _, c := range []struct {
		name                     string
		e                        entry
		source, params, location string
	}{
		{"from a source", entry{runner: runbook.NewRunner(runbook.Runbook{
			Name: "platform-ops/rds-status", Source: filepath.Join(remote, runbook.ManifestName), Dir: remote,
			Remote: &runbook.Remote{Source: "platform-ops"},
			Params: []config.ParamSpec{{Name: "who"}, {Name: "dry_run"}},
		})}, "platform-ops", "who, dry_run", "~/.local/share/den/sources/platform-ops/rds-status"},
		{"a folder in runbooks.dirs", entry{runner: runbook.NewRunner(runbook.Runbook{
			Name: "greet", Source: "/srv/runbooks/greet/runbook.yaml", Dir: "/srv/runbooks/greet",
		})}, "local", "–", "/srv/runbooks/greet"},
		{"a script in runbooks.dirs", entry{runner: runbook.NewRunner(runbook.Runbook{
			Name: "legacy", Source: filepath.Join(home, "ops", "legacy.sh"),
		})}, "local", "–", "~/ops"},
		{"inline, with a cwd", entry{runner: runbook.NewRunner(runbook.Runbook{Name: "ask", Cwd: home})}, "den.yaml", "–", "~"},
		{"inline", entry{runner: runbook.NewRunner(runbook.Runbook{Name: "ask"})}, "den.yaml", "–", "–"},
		{"a draft", entry{draft: &runbook.Draft{ID: "1", Name: "new"}}, "–", "–", "–"},
	} {
		if got := c.e.source(); got != c.source {
			t.Errorf("%s: SOURCE = %q, want %q", c.name, got, c.source)
		}
		if got := c.e.paramNames(); got != c.params {
			t.Errorf("%s: PARAMS = %q, want %q", c.name, got, c.params)
		}
		if got := c.e.location(); got != c.location {
			t.Errorf("%s: LOCATION = %q, want %q", c.name, got, c.location)
		}
	}
}

// REGION is the aws_region_code of the environment a runbook runs with,
// once however many of a sequence's environments share it.
func TestTheRegionCell(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	item := func(name, env string) config.RunbookSpec {
		return config.RunbookSpec{Name: name, Command: "true", Env: env}
	}
	reg, err := runbook.NewRegistry(&config.Config{
		Environments: map[string]config.EnvSpec{
			"eu": {AWSRegionCode: "eu-central-1"}, "eu-batch": {AWSRegionCode: "eu-central-1"},
			"us": {AWSRegionCode: "us-east-1"}, "lab": {AWSProfile: "lab"},
		},
		Runbooks: &config.RunbooksConfig{
			Items: []config.RunbookSpec{item("eu", "eu"), item("eu-batch", "eu-batch"), item("us", "us"), item("lab", "lab"), item("none", "")},
			Sequences: []config.SequenceSpec{
				{Name: "both sides", Steps: []string{"eu", "us"}},
				{Name: "all of eu", Steps: []string{"eu", "eu-batch", "lab"}},
			},
		},
	}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"eu": "eu-central-1", "us": "us-east-1", "lab": "–", "none": "–",
		"both sides": "mixed: eu-central-1, us-east-1", "all of eu": "eu-central-1",
	} {
		e, ok := lookup(reg, name)
		if !ok {
			t.Fatalf("no runbook %q", name)
		}
		if got := e.region(reg); got != want {
			t.Errorf("%s: REGION = %q, want %q", name, got, want)
		}
	}
	if got := (entry{draft: &runbook.Draft{ID: "1"}}).region(reg); got != "–" {
		t.Errorf("a draft: REGION = %q", got)
	}
}
