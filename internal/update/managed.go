package update

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/lukaszgard/den/internal/platform"
)

// Managed names the package manager that installed den and how to upgrade
// den with it. den does not replace a binary a package manager owns: the
// manager's records would then name a version that is not there, its next
// upgrade would undo the install, and a system package's /usr/bin/den is not
// den's to write.
type Managed struct {
	Name    string // Homebrew, Scoop, winget, apt, dnf or "the system package manager"
	Upgrade string // the command that upgrades den, or the page of the newer package
	// Runnable says den may run Upgrade itself, in the terminal, while it runs:
	// Homebrew, apt and dnf put the new binary in place of the old one under
	// the running den. Windows will not replace a running den.exe, so Scoop's
	// and winget's commands are only shown, as is a page.
	Runnable bool
	// Relaunch is the path that names den once the package manager has
	// upgraded it, which a restart executes: Homebrew deletes the versioned
	// folder the running binary came from and links the new one at
	// <prefix>/bin/den, while a Linux package replaces /usr/bin/den in place.
	Relaunch string
}

// How leads into Upgrade: "upgrade with" a command, or "install the newer
// package from" a page, when den knows no command for this system.
func (m Managed) How() string {
	if strings.HasPrefix(m.Upgrade, "https://") {
		return "install the newer package from"
	}
	return "upgrade with"
}

// Instruction is How and Upgrade in one line.
func (m Managed) Instruction() string { return m.How() + ": " + m.Upgrade }

// latestDownload serves the newest release's files by name: the Linux
// packages are named without a version for it.
const latestDownload = "https://github.com/lukaszgard/den/releases/latest/download/"

// ReleasesPage is the newest release's page, where its packages are listed.
const ReleasesPage = "https://github.com/lukaszgard/den/releases/latest"

var (
	homebrew = Managed{Name: "Homebrew", Upgrade: "brew upgrade lukaszgard/den/den", Runnable: true}
	scoop    = Managed{Name: "Scoop", Upgrade: "scoop update den"}
	winget   = Managed{Name: "winget", Upgrade: "winget upgrade lukaszgard.den"}
)

// ManagerOf is ManagedBy for this machine: its OS, architecture and
// environment, and on Linux its distribution family.
func ManagerOf(exe string) (Managed, bool) {
	family := ""
	if runtime.GOOS == "linux" {
		family = platform.Detect().Distro
	}
	return ManagedBy(exe, runtime.GOOS, runtime.GOARCH, os.Getenv, family)
}

// ManagedBy reports which package manager installed the den binary at exe, a
// path with its symlinks resolved (Executable), on goos. getenv reads Scoop's
// roots; family, the Linux distribution family platform.Detect reports, and
// goarch pick the command that installs a newer Linux package.
//
// Paths are compared segment by segment, so a directory that only starts
// like one of these (~/Caskroomish/den) is not taken for it.
func ManagedBy(exe, goos, goarch string, getenv func(string) string, family string) (Managed, bool) {
	segs := segments(exe, goos)
	if goos == "windows" {
		return managedOnWindows(segs, getenv)
	}
	// A cask keeps the binary in <prefix>/Caskroom/den/<version>/, a formula
	// in <prefix>/Cellar/den/<version>/bin/, on macOS and on Linux; what is on
	// PATH is a symlink to it.
	for _, dir := range []string{"Caskroom", "Cellar"} {
		if i := under(segs, dir, "den"); i >= 0 {
			mg := homebrew
			mg.Relaunch = "/" + strings.Join(append(segs[:i:i], "bin", "den"), "/")
			return mg, true
		}
	}
	// The .deb, .rpm, .apk and Arch packages install /usr/bin/den, where
	// nothing else of den's puts it: install.sh defaults to ~/.local/bin.
	if goos == "linux" && exe == "/usr/bin/den" {
		return linuxPackage(family, goarch), true
	}
	return Managed{}, false
}

func managedOnWindows(segs []string, getenv func(string) string) (Managed, bool) {
	// A portable winget package is unpacked into
	// …\WinGet\Packages\<identifier>_<source>\, per user under
	// %LOCALAPPDATA%\Microsoft and per machine under %ProgramFiles%.
	for i := 0; i+2 < len(segs); i++ {
		if strings.EqualFold(segs[i], "WinGet") && strings.EqualFold(segs[i+1], "Packages") &&
			strings.HasPrefix(strings.ToLower(segs[i+2]), "lukaszgard.den_") {
			return winget, true
		}
	}
	// Scoop keeps an app in <root>\apps\den\<version or current>\.
	for _, root := range scoopRoots(getenv) {
		r := append(segments(root, "windows"), "apps", "den")
		if len(r) > 2 && hasPrefixFold(segs, r) && len(segs) > len(r) {
			return scoop, true
		}
	}
	return Managed{}, false
}

// scoopRoots are where Scoop installs: per user $SCOOP, by default
// %USERPROFILE%\scoop, and for everyone $SCOOP_GLOBAL, by default
// %ProgramData%\scoop.
func scoopRoots(getenv func(string) string) []string {
	var roots []string
	if s := getenv("SCOOP"); s != "" {
		roots = append(roots, s)
	} else if home := getenv("USERPROFILE"); home != "" {
		roots = append(roots, home+`\scoop`)
	}
	switch {
	case getenv("SCOOP_GLOBAL") != "":
		roots = append(roots, getenv("SCOOP_GLOBAL"))
	case getenv("ProgramData") != "":
		roots = append(roots, getenv("ProgramData")+`\scoop`)
	default:
		roots = append(roots, `C:\ProgramData\scoop`)
	}
	return roots
}

// linuxPackage is how a Linux package of den is upgraded: there is no apt or
// dnf repository, so it is the newer package installed over this one. The
// families den knows get a command; any other gets the release page.
func linuxPackage(family, goarch string) Managed {
	pkg := "den_linux_" + goarch
	switch family {
	case platform.Debian:
		return Managed{Name: "apt", Upgrade: "curl -fsSLO " + latestDownload + pkg + ".deb && sudo apt install ./" + pkg + ".deb",
			Runnable: true, Relaunch: "/usr/bin/den"}
	case platform.Fedora:
		return Managed{Name: "dnf", Upgrade: "sudo dnf install " + latestDownload + pkg + ".rpm",
			Runnable: true, Relaunch: "/usr/bin/den"}
	}
	return Managed{Name: "the system package manager", Upgrade: ReleasesPage}
}

// segments splits a path into its names: on backslashes and slashes on
// Windows, on slashes elsewhere. Empty names (a leading slash, doubled
// separators) are dropped.
func segments(path, goos string) []string {
	if goos == "windows" {
		path = strings.ReplaceAll(path, `\`, "/")
	}
	var out []string
	for s := range strings.SplitSeq(path, "/") {
		if s != "" && s != "." {
			out = append(out, s)
		}
	}
	return out
}

// under is the index of dir in segs when dir/name appears there with
// something below it, and -1 otherwise.
func under(segs []string, dir, name string) int {
	for i := 0; i+2 < len(segs); i++ {
		if segs[i] == dir && segs[i+1] == name {
			return i
		}
	}
	return -1
}

// hasPrefixFold reports whether segs starts with prefix, ignoring case as
// Windows does.
func hasPrefixFold(segs, prefix []string) bool {
	if len(segs) < len(prefix) {
		return false
	}
	for i, p := range prefix {
		if !strings.EqualFold(segs[i], p) {
			return false
		}
	}
	return true
}

// VersionOf asks the den at exe for its version, the one `den --version`
// prints first ("den 1.14.1 (commit …)"). After a package manager has run, it
// tells whether the manager installed a newer den or had nothing newer to give:
// both end without an error.
func VersionOf(ctx context.Context, exe string) (string, error) {
	out, err := exec.CommandContext(ctx, exe, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("%s --version: %w", exe, err)
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 || fields[0] != "den" {
		return "", fmt.Errorf("%s --version printed %q, not den's version", exe, strings.TrimSpace(string(out)))
	}
	return fields[1], nil
}
