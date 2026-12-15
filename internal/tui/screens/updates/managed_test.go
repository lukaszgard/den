package updates

import (
	"strings"
	"testing"

	"github.com/lukaszgard/den/internal/config"
	"github.com/lukaszgard/den/internal/tui/applog"
	"github.com/lukaszgard/den/internal/tui/components"
	"github.com/lukaszgard/den/internal/tui/msgs"
	"github.com/lukaszgard/den/internal/tui/testkeys"
	"github.com/lukaszgard/den/internal/update"

	"github.com/charmbracelet/x/ansi"
)

// A den a package manager installed is that manager's to upgrade: the pane
// still says a newer release is out, but i installs nothing and the pane
// gives the manager's command instead, which y copies.

var brew = update.Managed{Name: "Homebrew", Upgrade: "brew upgrade lukaszgard/den/den"}

// managedPane runs 1.0.0, installed by Homebrew, and has found v9.9.9.
func managedPane(t *testing.T) Model {
	t.Helper()
	m := New("1.0.0", nil, applog.New(), nil, 100, 40)
	m.newSource = func(*config.UpdatesConfig) update.Source { return update.Source{} }
	mg := brew
	m.managed = &mg
	rel := update.Release{Version: "v9.9.9", Archive: "den.tar.gz", ArchiveURL: "https://example.invalid/v9.9.9"}
	m, _ = m.Update(msgs.UpdateCheckResultMsg{Latest: "v9.9.9", Release: rel}, false)
	return m
}

// copyTo makes the clipboard a variable of the test.
func copyTo(t *testing.T) *string {
	t.Helper()
	var copied string
	saved := components.WriteClipboard
	components.WriteClipboard = func(text string) error { copied = text; return nil }
	t.Cleanup(func() { components.WriteClipboard = saved })
	return &copied
}

func TestManagedDenShowsTheUpgradeCommand(t *testing.T) {
	m := managedPane(t)
	view := ansi.Strip(m.View(100, 40, true))
	for _, want := range []string{"↑ v9.9.9 available", "installed by Homebrew", "Installed by Homebrew — upgrade with:",
		"brew upgrade lukaszgard/den/den", "y: copy upgrade command"} {
		if !strings.Contains(view, want) {
			t.Errorf("view misses %q:\n%s", want, view)
		}
	}
	for _, unwanted := range []string{"i: install", "auto-install", "Download the release archive"} {
		if strings.Contains(view, unwanted) {
			t.Errorf("view offers den's own install (%q):\n%s", unwanted, view)
		}
	}
}

func TestManagedDenInstallsNothing(t *testing.T) {
	m := managedPane(t)
	m, cmd := m.Update(testkeys.Press("i"), true)
	if m.state != stateUpdateAvailable || m.Progress() != nil {
		t.Fatalf("i started an install over Homebrew's den (state %d)", m.state)
	}
	if cmd == nil {
		t.Fatal("i should say why it installs nothing")
	}
	flash, ok := cmd().(msgs.StatusFlashMsg)
	if !ok || !flash.Warn || !strings.Contains(flash.Text, "Homebrew") || !strings.Contains(flash.Text, "y copies") {
		t.Fatalf("i = %#v, want a flash naming Homebrew and y", flash)
	}

	copied := copyTo(t)
	_, cmd = m.Update(testkeys.Press("y"), true)
	if cmd == nil {
		t.Fatal("y should copy the upgrade command")
	}
	if msg := cmd(); msg == nil {
		t.Fatal("the copy should flash")
	}
	if *copied != brew.Upgrade {
		t.Fatalf("copied %q, want %q", *copied, brew.Upgrade)
	}
}

func TestManagedDenPickerInstallsNothing(t *testing.T) {
	m := managedPane(t)
	m, _ = m.Update(msgs.UpdateReleasesMsg{Releases: pickerList()}, false)
	m = press(m, "v")
	view := screen(m)
	if strings.Contains(view, "enter: install") {
		t.Errorf("the picker offers to install over Homebrew's den:\n%s", view)
	}
	m = press(m, "down", "enter") // v1.7.2: an upgrade the picker could install
	if m.picker.confirm {
		t.Fatal("enter asked to install over Homebrew's den")
	}
	if view := screen(m); !strings.Contains(view, "Installed by Homebrew — upgrade with: brew upgrade lukaszgard/den/den") {
		t.Fatalf("enter should say who upgrades den:\n%s", view)
	}
}

func TestManagedDenHelpSaysWhoUpgrades(t *testing.T) {
	m := press(managedPane(t), "h")
	view := ansi.Strip(m.View(100, 80, true)) // tall enough for the whole box
	for _, want := range []string{"Installed by Homebrew", "brew upgrade lukaszgard/den/den", "copy the Homebrew upgrade command",
		"updates.pin and updates.channel do not apply"} {
		if !strings.Contains(view, want) {
			t.Errorf("help misses %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "auto-install") {
		t.Errorf("help offers den's own install:\n%s", view)
	}
}
