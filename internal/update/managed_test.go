package update

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukaszgard/den/internal/platform"
)

// den must not replace a binary a package manager owns, and must not refuse
// to update one it installed itself: a path that only looks like a package
// manager's stays den's.
func TestManagedBy(t *testing.T) {
	windowsEnv := map[string]string{
		"USERPROFILE": `C:\Users\ana`,
		"ProgramData": `C:\ProgramData`,
	}
	customScoop := map[string]string{
		"SCOOP":        `D:\tools\scoop`,
		"SCOOP_GLOBAL": `E:\shared\scoop`,
		"USERPROFILE":  `C:\Users\ana`,
	}
	for _, c := range []struct {
		name, exe, goos, family string
		env                     map[string]string
		want                    string // Managed.Name; "" for none
	}{
		// Homebrew: casks and formulas, Apple silicon, Intel and Linux prefixes.
		{"cask, Apple silicon", "/opt/homebrew/Caskroom/den/1.14.0/den", "darwin", "", nil, "Homebrew"},
		{"cask, Intel", "/usr/local/Caskroom/den/1.14.0/den", "darwin", "", nil, "Homebrew"},
		{"cask, Linux", "/home/linuxbrew/.linuxbrew/Caskroom/den/1.14.0/den", "linux", platform.Debian, nil, "Homebrew"},
		{"formula", "/opt/homebrew/Cellar/den/1.14.0/bin/den", "darwin", "", nil, "Homebrew"},
		{"another cask", "/opt/homebrew/Caskroom/dent/1.0.0/den", "darwin", "", nil, ""},
		{"look-alike directory", "/home/x/Caskroomish/den", "linux", platform.Debian, nil, ""},
		{"Caskroom/den with nothing below", "/home/x/Caskroom/den", "linux", platform.Debian, nil, ""},
		{"install.sh default", "/home/x/.local/bin/den", "linux", platform.Debian, nil, ""},
		{"install.sh default, macOS", "/Users/x/.local/bin/den", "darwin", "", nil, ""},
		{"go install", "/Users/x/go/bin/den", "darwin", "", nil, ""},
		{"by hand into /usr/local/bin", "/usr/local/bin/den", "linux", platform.Debian, nil, ""},
		{"/usr/bin on macOS", "/usr/bin/den", "darwin", "", nil, ""},

		// Linux packages: the family picks the command.
		{"deb", "/usr/bin/den", "linux", platform.Debian, nil, "apt"},
		{"rpm", "/usr/bin/den", "linux", platform.Fedora, nil, "dnf"},
		{"Arch or Alpine", "/usr/bin/den", "linux", platform.OtherDistro, nil, "the system package manager"},
		{"another bin", "/usr/bin/den2", "linux", platform.Debian, nil, ""},

		// Scoop, at its default roots and at roots of one's own.
		{"scoop, per user", `C:\Users\ana\scoop\apps\den\current\den.exe`, "windows", "", windowsEnv, "Scoop"},
		{"scoop, a version", `C:\Users\ana\scoop\apps\den\1.14.0\den.exe`, "windows", "", windowsEnv, "Scoop"},
		{"scoop, other case", `c:\users\ANA\Scoop\Apps\Den\current\den.exe`, "windows", "", windowsEnv, "Scoop"},
		{"scoop, global", `C:\ProgramData\scoop\apps\den\current\den.exe`, "windows", "", windowsEnv, "Scoop"},
		{"scoop, global without ProgramData", `C:\ProgramData\scoop\apps\den\current\den.exe`, "windows", "", map[string]string{}, "Scoop"},
		{"scoop, $SCOOP", `D:\tools\scoop\apps\den\current\den.exe`, "windows", "", customScoop, "Scoop"},
		{"scoop, $SCOOP_GLOBAL", `E:\shared\scoop\apps\den\current\den.exe`, "windows", "", customScoop, "Scoop"},
		{"scoop default root when $SCOOP is set", `C:\Users\ana\scoop\apps\den\current\den.exe`, "windows", "", customScoop, ""},
		{"another scoop app", `C:\Users\ana\scoop\apps\dent\current\den.exe`, "windows", "", windowsEnv, ""},
		{"apps\\den outside scoop", `C:\Users\ana\apps\den\current\den.exe`, "windows", "", windowsEnv, ""},

		// winget, per user and per machine.
		{"winget, per user", `C:\Users\ana\AppData\Local\Microsoft\WinGet\Packages\lukaszgard.den_Microsoft.Winget.Source_8wekyb3d8bbwe\den.exe`, "windows", "", windowsEnv, "winget"},
		{"winget, per machine", `C:\Program Files\WinGet\Packages\lukaszgard.den_Microsoft.Winget.Source_8wekyb3d8bbwe\den.exe`, "windows", "", windowsEnv, "winget"},
		{"winget, another package", `C:\Users\ana\AppData\Local\Microsoft\WinGet\Packages\someone.den_Microsoft.Winget.Source_8wekyb3d8bbwe\den.exe`, "windows", "", windowsEnv, ""},
		{"winget, a look-alike id", `C:\Users\ana\AppData\Local\Microsoft\WinGet\Packages\lukaszgard.dent_x\den.exe`, "windows", "", windowsEnv, ""},

		// What den installs itself on Windows.
		{"install.ps1", `C:\Users\ana\AppData\Local\Programs\den\den.exe`, "windows", "", windowsEnv, ""},
		{"Caskroom on Windows", `C:\Caskroom\den\1.0\den.exe`, "windows", "", windowsEnv, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			getenv := func(k string) string { return c.env[k] }
			got, ok := ManagedBy(c.exe, c.goos, "amd64", getenv, c.family)
			if ok != (c.want != "") || got.Name != c.want {
				t.Fatalf("ManagedBy(%q, %s) = %+v, %v; want %q", c.exe, c.goos, got, ok, c.want)
			}
			if ok && got.Upgrade == "" {
				t.Fatalf("%s has no upgrade command", got.Name)
			}
		})
	}
}

// The commands are the ones docs/install gives; a Linux package names the
// architecture of the den that runs.
func TestManagedUpgradeCommands(t *testing.T) {
	none := func(string) string { return "" }
	for _, c := range []struct {
		exe, goos, goarch, family, want string
	}{
		{"/opt/homebrew/Caskroom/den/1.14.0/den", "darwin", "arm64", "", "brew upgrade lukaszgard/den/den"},
		{`C:\Users\ana\AppData\Local\Microsoft\WinGet\Packages\lukaszgard.den_x\den.exe`, "windows", "amd64", "", "winget upgrade lukaszgard.den"},
		{"/usr/bin/den", "linux", "arm64", platform.Debian,
			"curl -fsSLO https://github.com/lukaszgard/den/releases/latest/download/den_linux_arm64.deb && sudo apt install ./den_linux_arm64.deb"},
		{"/usr/bin/den", "linux", "amd64", platform.Fedora,
			"sudo dnf install https://github.com/lukaszgard/den/releases/latest/download/den_linux_amd64.rpm"},
		{"/usr/bin/den", "linux", "amd64", platform.OtherDistro, ReleasesPage},
	} {
		got, _ := ManagedBy(c.exe, c.goos, c.goarch, none, c.family)
		if got.Upgrade != c.want {
			t.Errorf("%s on %s/%s: upgrade = %q, want %q", c.exe, c.goos, c.family, got.Upgrade, c.want)
		}
	}
	scoopAt := func(k string) string { return map[string]string{"USERPROFILE": `C:\Users\ana`}[k] }
	if got, _ := ManagedBy(`C:\Users\ana\scoop\apps\den\current\den.exe`, "windows", "amd64", scoopAt, ""); got.Upgrade != "scoop update den" {
		t.Errorf("scoop upgrade = %q", got.Upgrade)
	}
}

func TestManagedInstruction(t *testing.T) {
	if got := homebrew.Instruction(); got != "upgrade with: brew upgrade lukaszgard/den/den" {
		t.Errorf("a command = %q", got)
	}
	page := Managed{Name: "the system package manager", Upgrade: ReleasesPage}
	if got := page.Instruction(); got != "install the newer package from: "+ReleasesPage {
		t.Errorf("a page says what to do there: %q", got)
	}
}

// den runs the upgrade itself only where the new binary can replace the one
// that runs, and restarts through the path the manager links it at: Homebrew
// deletes the versioned folder the running den came from.
func TestManagedRunnableAndRelaunch(t *testing.T) {
	env := func(k string) string { return map[string]string{"USERPROFILE": `C:\Users\ana`}[k] }
	for _, c := range []struct {
		exe, goos, family string
		runnable          bool
		relaunch          string
	}{
		{"/opt/homebrew/Caskroom/den/1.14.0/den", "darwin", "", true, "/opt/homebrew/bin/den"},
		{"/usr/local/Caskroom/den/1.14.0/den", "darwin", "", true, "/usr/local/bin/den"},
		{"/home/linuxbrew/.linuxbrew/Caskroom/den/1.14.0/den", "linux", platform.Debian, true, "/home/linuxbrew/.linuxbrew/bin/den"},
		{"/opt/homebrew/Cellar/den/1.14.0/bin/den", "darwin", "", true, "/opt/homebrew/bin/den"},
		{"/usr/bin/den", "linux", platform.Debian, true, "/usr/bin/den"},
		{"/usr/bin/den", "linux", platform.Fedora, true, "/usr/bin/den"},
		{"/usr/bin/den", "linux", platform.OtherDistro, false, ""},
		{`C:\Users\ana\scoop\apps\den\current\den.exe`, "windows", "", false, ""},
		{`C:\Users\ana\AppData\Local\Microsoft\WinGet\Packages\lukaszgard.den_x\den.exe`, "windows", "", false, ""},
	} {
		got, ok := ManagedBy(c.exe, c.goos, "arm64", env, c.family)
		if !ok || got.Runnable != c.runnable || got.Relaunch != c.relaunch {
			t.Errorf("%s on %s: %+v, %v; want runnable=%v relaunch=%q", c.exe, c.goos, got, ok, c.runnable, c.relaunch)
		}
	}
}

// VersionOf reads the version `den --version` prints first, and refuses what
// is not den's answer.
func TestVersionOf(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in binaries are shell scripts")
	}
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil { //nolint:gosec // a stand-in binary
			t.Fatal(err)
		}
		return p
	}
	ctx := context.Background()
	if v, err := VersionOf(ctx, write("den", `echo "den 1.14.1 (commit abc1234, built 2026-12-16T10:00:00Z)"`)); err != nil || v != "1.14.1" {
		t.Errorf("VersionOf = %q, %v; want 1.14.1", v, err)
	}
	if _, err := VersionOf(ctx, write("other", `echo "something 2.0"`)); err == nil || !strings.Contains(err.Error(), "not den's version") {
		t.Errorf("another program's answer: err = %v", err)
	}
	if _, err := VersionOf(ctx, write("broken", "exit 3")); err == nil {
		t.Error("a failing binary must be an error")
	}
	if _, err := VersionOf(ctx, filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing binary must be an error")
	}
}
