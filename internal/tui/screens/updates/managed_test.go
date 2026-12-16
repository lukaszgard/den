package updates

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lukaszgard/den/internal/config"
	"github.com/lukaszgard/den/internal/tui/applog"
	"github.com/lukaszgard/den/internal/tui/components"
	"github.com/lukaszgard/den/internal/tui/msgs"
	"github.com/lukaszgard/den/internal/tui/testkeys"
	"github.com/lukaszgard/den/internal/update"

	"github.com/charmbracelet/x/ansi"
)

// A den a package manager installed is that manager's to upgrade: the pane
// still says a newer release is out and never installs over it. Where the new
// binary can replace the running one (Homebrew, apt, dnf), i runs the
// manager's command in the terminal den hands it, and a restart goes through
// the path the manager links den at; elsewhere (Scoop, winget) the pane only
// shows the command, which y copies.

var (
	scoopDen = update.Managed{Name: "Scoop", Upgrade: "scoop update den"}
	brewDen  = update.Managed{Name: "Homebrew", Upgrade: "brew upgrade lukaszgard/den/den", Runnable: true,
		Relaunch: "/opt/homebrew/bin/den"}
)

// managedPane runs 1.0.0, installed by mg, and has found v9.9.9.
func managedPane(t *testing.T, mg update.Managed) Model {
	t.Helper()
	m := New("1.0.0", nil, applog.New(), nil, 100, 40)
	m.newSource = func(*config.UpdatesConfig) update.Source { return update.Source{} }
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

func view(m Model) string { return ansi.Strip(m.View(100, 40, true)) }

func TestManagedDenShowsTheUpgradeCommand(t *testing.T) {
	m := managedPane(t, scoopDen)
	v := view(m)
	for _, want := range []string{"↑ v9.9.9 available", "installed by Scoop", "Installed by Scoop — upgrade with:",
		"scoop update den", "y: copy upgrade command"} {
		if !strings.Contains(v, want) {
			t.Errorf("view misses %q:\n%s", want, v)
		}
	}
	for _, unwanted := range []string{"i: install", "i: upgrade", "auto-install", "Download the release archive"} {
		if strings.Contains(v, unwanted) {
			t.Errorf("view offers an install (%q):\n%s", unwanted, v)
		}
	}
}

// Scoop cannot replace a running den.exe: i only says what to do.
func TestScoopDenInstallsNothing(t *testing.T) {
	m := managedPane(t, scoopDen)
	m, cmd := m.Update(testkeys.Press("i"), true)
	if m.state != stateUpdateAvailable || m.Progress() != nil || m.confirmUpgrade {
		t.Fatalf("i started something over Scoop's den (state %d)", m.state)
	}
	if cmd == nil {
		t.Fatal("i should say why it installs nothing")
	}
	flash, ok := cmd().(msgs.StatusFlashMsg)
	if !ok || !flash.Warn || !strings.Contains(flash.Text, "Scoop") || !strings.Contains(flash.Text, "y copies") {
		t.Fatalf("i = %#v, want a flash naming Scoop and y", flash)
	}

	copied := copyTo(t)
	_, cmd = m.Update(testkeys.Press("y"), true)
	if cmd == nil {
		t.Fatal("y should copy the upgrade command")
	}
	if msg := cmd(); msg == nil {
		t.Fatal("the copy should flash")
	}
	if *copied != scoopDen.Upgrade {
		t.Fatalf("copied %q, want %q", *copied, scoopDen.Upgrade)
	}
}

func TestManagedDenPickerInstallsNothing(t *testing.T) {
	for _, mg := range []update.Managed{scoopDen, brewDen} {
		m := managedPane(t, mg)
		m, _ = m.Update(msgs.UpdateReleasesMsg{Releases: pickerList()}, false)
		m = press(m, "v")
		if v := screen(m); strings.Contains(v, "enter: install") {
			t.Errorf("the picker offers to install over %s's den:\n%s", mg.Name, v)
		}
		m = press(m, "down", "enter") // v1.7.2: an upgrade the picker could install
		if m.picker.confirm {
			t.Fatalf("enter asked to install over %s's den", mg.Name)
		}
		if v := screen(m); !strings.Contains(v, "Installed by "+mg.Name+" — upgrade with: "+mg.Upgrade) {
			t.Fatalf("enter should say who upgrades den:\n%s", v)
		}
	}
}

func TestManagedDenHelpSaysWhoUpgrades(t *testing.T) {
	m := press(managedPane(t, scoopDen), "h")
	v := ansi.Strip(m.View(100, 80, true)) // tall enough for the whole box
	for _, want := range []string{"Installed by Scoop", "scoop update den", "copy the Scoop upgrade command",
		"updates.pin and updates.channel do not apply"} {
		if !strings.Contains(v, want) {
			t.Errorf("help misses %q:\n%s", want, v)
		}
	}
	for _, unwanted := range []string{"auto-install", "i runs it here", "upgrade with Scoop, in this terminal"} {
		if strings.Contains(v, unwanted) {
			t.Errorf("help offers an install (%q):\n%s", unwanted, v)
		}
	}

	m = press(managedPane(t, brewDen), "h")
	v = ansi.Strip(m.View(100, 80, true))
	for _, want := range []string{"i runs it here", "upgrade with Homebrew, in this terminal", "restart into the version it installed"} {
		if !strings.Contains(v, want) {
			t.Errorf("Homebrew's help misses %q:\n%s", want, v)
		}
	}
}

// i asks first, and only y hands the terminal to Homebrew.
func TestHomebrewDenUpgradesAfterAQuestion(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // the folder the command runs in
	m := managedPane(t, brewDen)
	if v := view(m); !strings.Contains(v, "i: upgrade") || !strings.Contains(v, "y: copy command") {
		t.Fatalf("Homebrew's den should offer i and y:\n%s", v)
	}

	m = press(m, "i")
	v := view(m)
	for _, want := range []string{"Upgrade with Homebrew?", "den hands the terminal to:", "brew upgrade lukaszgard/den/den", "y: upgrade  n: cancel"} {
		if !strings.Contains(v, want) {
			t.Errorf("the question misses %q:\n%s", want, v)
		}
	}
	m = press(m, "enter") // not an answer
	if !m.confirmUpgrade {
		t.Fatal("only y or n answers the question")
	}
	m = press(m, "n")
	if m.confirmUpgrade || m.state != stateUpdateAvailable {
		t.Fatalf("n should cancel (state %d)", m.state)
	}

	m = press(m, "i")
	m, cmd := m.Update(testkeys.Press("y"), true)
	if cmd == nil || m.state != stateUpgrading || m.confirmUpgrade {
		t.Fatalf("y should hand the terminal to Homebrew (state %d, cmd %v)", m.state, cmd != nil)
	}
	if v := view(m); !strings.Contains(v, "Upgrading with Homebrew") {
		t.Errorf("the pane should say Homebrew is upgrading:\n%s", v)
	}
	if m2 := press(m, "c"); m2.state != stateUpgrading {
		t.Fatal("keys must wait while the package manager runs")
	}
}

// After Homebrew succeeds, den asks the den Homebrew linked its version and
// offers to restart into it through that path.
func TestHomebrewUpgradeOffersTheRestart(t *testing.T) {
	m := managedPane(t, brewDen)
	var asked string
	m.versionOf = func(_ context.Context, exe string) (string, error) { asked = exe; return "9.9.9", nil }
	m.state = stateUpgrading

	m, cmd := m.Update(msgs.UpdateUpgradeRanMsg{Manager: "Homebrew"}, false)
	if cmd == nil {
		t.Fatal("a successful upgrade should check the version it installed")
	}
	checked, ok := cmd().(msgs.UpdateUpgradeCheckedMsg)
	if !ok || checked.Version != "9.9.9" || asked != "/opt/homebrew/bin/den" {
		t.Fatalf("check = %#v, asked %q; want 9.9.9 from /opt/homebrew/bin/den", checked, asked)
	}
	m, _ = m.Update(checked, false)
	if m.state != stateInstallDone || m.release.Version != "v9.9.9" {
		t.Fatalf("state %d, release %q; want done with v9.9.9", m.state, m.release.Version)
	}
	if !update.CanReexec {
		return
	}
	if !m.ShowingRestartPrompt() {
		t.Fatal("the upgrade should offer a restart")
	}
	m, cmd = m.Update(testkeys.Press("y"), true)
	if cmd == nil {
		t.Fatal("y should restart")
	}
	restart, ok := cmd().(msgs.UpdateRestartMsg)
	if !ok || restart.Exe != "/opt/homebrew/bin/den" || restart.Version != "v9.9.9" {
		t.Fatalf("restart = %#v, want v9.9.9 through /opt/homebrew/bin/den", restart)
	}
	if v := view(m); !strings.Contains(v, "✓ Homebrew installed v9.9.9") {
		t.Errorf("the pane should say Homebrew installed it:\n%s", v)
	}
}

// A manager whose index has no newer den yet succeeds and installs nothing:
// den says so rather than offer a restart into the same version.
func TestHomebrewWithNothingNewerSaysSo(t *testing.T) {
	m := managedPane(t, brewDen)
	m.versionOf = func(context.Context, string) (string, error) { return "1.0.0", nil }
	m, cmd := m.Update(msgs.UpdateUpgradeRanMsg{Manager: "Homebrew"}, false)
	m, _ = m.Update(cmd(), false)
	if m.state != stateUpdateAvailable || m.ShowingRestartPrompt() {
		t.Fatalf("state %d, restart prompt %v; want the offer back, no restart", m.state, m.ShowingRestartPrompt())
	}
	if v := view(m); !strings.Contains(v, "Homebrew installed nothing newer than 1.0.0") {
		t.Errorf("the pane should say nothing was installed:\n%s", v)
	}
	// A new check forgets it.
	m, _ = m.Update(msgs.UpdateCheckResultMsg{Latest: "v9.9.9"}, false)
	if strings.Contains(view(m), "installed nothing newer") {
		t.Error("the note should go with the next check")
	}
}

func TestFailedHomebrewUpgradeSaysHowItEnded(t *testing.T) {
	m := managedPane(t, brewDen)
	m, cmd := m.Update(msgs.UpdateUpgradeRanMsg{Manager: "Homebrew", Err: errors.New("exit status 1")}, false)
	if cmd != nil || m.state != stateInstallError || m.ShowingRestartPrompt() {
		t.Fatalf("state %d, cmd %v; want an error and nothing more", m.state, cmd != nil)
	}
	v := view(m)
	for _, want := range []string{"Upgrade failed", "Homebrew did not upgrade den", "exit status 1", "i: upgrade", "y: copy command"} {
		if !strings.Contains(v, want) {
			t.Errorf("view misses %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "i: install") || strings.Contains(v, "Install failed") {
		t.Errorf("a failed upgrade must not offer den's own install:\n%s", v)
	}
	// i asks again, as before the failure.
	if m = press(m, "i"); !m.confirmUpgrade {
		t.Fatal("i should offer the upgrade again after a failure")
	}

	m = managedPane(t, brewDen)
	m.versionOf = func(context.Context, string) (string, error) {
		return "", errors.New("/opt/homebrew/bin/den --version: no such file")
	}
	m, cmd = m.Update(msgs.UpdateUpgradeRanMsg{Manager: "Homebrew"}, false)
	m, _ = m.Update(cmd(), false)
	if m.state != stateInstallError || !strings.Contains(view(m), "could not tell which version it installed") {
		t.Fatalf("an unreadable version should be an error:\n%s", view(m))
	}
}

// The command runs in the folder den made for it, prints what it runs, and
// holds its output until Enter, keeping the command's exit status.
func TestUpgradeCommandHoldsItsOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no package manager den runs on Windows")
	}
	dir := t.TempDir()
	cmd := upgradeCommand("echo upgraded; pwd", dir)
	if cmd.Dir != dir {
		t.Fatalf("Dir = %q, want %q", cmd.Dir, dir)
	}
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader("\n"), &out, &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, want := range []string{"$ echo upgraded; pwd", "upgraded", "Done. Press Enter to return to den."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output misses %q:\n%s", want, out.String())
		}
	}

	failing := upgradeCommand("exit 3", t.TempDir())
	out.Reset()
	failing.Stdin, failing.Stdout, failing.Stderr = strings.NewReader("\n"), &out, &out
	var exitErr *exec.ExitError
	if err := failing.Run(); !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("err = %v, want exit status 3\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "It ended with exit status 3. Press Enter to return to den.") {
		t.Errorf("output should say how it ended:\n%s", out.String())
	}
}

// ctrl+c at the prompt after a finished upgrade is Enter: den must not report
// the upgrade as interrupted.
func TestCtrlCAtThePromptKeepsTheStatus(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no package manager den runs on Windows")
	}
	cmd := upgradeCommand("echo upgraded", t.TempDir())
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close() //nolint:errcheck
	var out syncBuffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "Press Enter") {
		if time.Now().After(deadline) {
			t.Fatalf("no prompt:\n%s", out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("ctrl+c at the prompt ended it with %v, want the command's status 0\n%s", err, out.String())
	}
}

// syncBuffer is a bytes.Buffer the command writes to while the test reads.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
