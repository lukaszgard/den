# Install

Install den with your package manager, with one command, or by hand

## What it is

den installs, and upgrades, in whichever way suits the machine:

- **A package manager**: Homebrew on macOS and Linux, Scoop or winget on Windows, or a
  `.deb`, `.rpm`, `.apk` or Arch package on Linux. The package manager then upgrades den
  along with everything else it installed, and den's [Updates](../updates/README.md) pane
  leaves the upgrade to it.
- **The install scripts**, `install.sh` (macOS and Linux) and `install.ps1` (Windows):
  they install the latest den release, or the one you name, check the download against
  the release's `checksums.txt` and put `den` where you say. den upgrades itself from the
  Updates pane.
- **By hand** from a release archive, or **from source** with `go install`.

Every one of them installs the same release from the project's GitHub Releases, which
is also what the Updates pane reads. Each release publishes the scripts next to
`latest.json`, so the script you fetch is the one that matches the newest release. A
team that hosts its own copy of the releases in S3 points the scripts at it with
`DEN_INSTALL_BASE`.

## Package managers

| OS | Install | Upgrade |
|----|---------|---------|
| macOS, Linux | `brew install lukaszgard/den/den` | `brew upgrade lukaszgard/den/den` |
| Windows | `scoop bucket add den https://github.com/lukaszgard/homebrew-den`, then `scoop install den/den` | `scoop update den` |
| Windows | `winget install lukaszgard.den` | `winget upgrade lukaszgard.den` |
| Debian, Ubuntu | `curl -fsSLO https://github.com/lukaszgard/den/releases/latest/download/den_linux_amd64.deb && sudo apt install ./den_linux_amd64.deb` | the same command |
| Fedora, RHEL | `sudo dnf install https://github.com/lukaszgard/den/releases/latest/download/den_linux_amd64.rpm` | the same command |
| Arch | `sudo pacman -U https://github.com/lukaszgard/den/releases/latest/download/den_linux_amd64.pkg.tar.zst` | the same command |
| Alpine | `curl -fsSLO https://github.com/lukaszgard/den/releases/latest/download/den_linux_amd64.apk && sudo apk add --allow-untrusted ./den_linux_amd64.apk` | the same command |

On an arm64 Linux machine, write `arm64` for `amd64`. Each installs the shell
completions for bash, zsh and fish too. Then check what the rest of your setup needs:

```sh
den doctor
den init --profile acme-dev
```

### Homebrew (macOS and Linux)

```sh
brew install lukaszgard/den/den     # install
brew upgrade lukaszgard/den/den     # upgrade
brew uninstall lukaszgard/den/den   # uninstall
```

In den itself, the Updates panel says when a newer den is out, and `i` there runs
`brew upgrade lukaszgard/den/den` for you; the same goes for the apt and dnf commands
below.

den comes from the tap [lukaszgard/homebrew-den](https://github.com/lukaszgard/homebrew-den),
as a cask: the release's own archive, the same binary the scripts install. On Linux it
needs Homebrew 4.5 or newer, the first to install a cask there.

`brew uninstall --zap lukaszgard/den/den` also removes what den wrote for itself: its
run history and update skip list (`~/.local/state/den`) and its runbook sources
(`~/.local/share/den`). It never touches `~/.config/den`, which holds your own
`den.yaml`, VPN settings and runbooks; delete that yourself when you want it gone.

**Gatekeeper.** den is not signed or notarized by Apple, and macOS refuses to start a
quarantined program that is not ("den is damaged and can't be opened"). The cask clears
the quarantine flag when it installs den, so it starts without a dialog. The scripts
download with `curl`, which sets no quarantine flag. An archive you downloaded with a
browser has one: clear it on the extracted binary with

```sh
xattr -d com.apple.quarantine den
```

### Scoop (Windows)

```powershell
scoop bucket add den https://github.com/lukaszgard/homebrew-den   # once
scoop install den/den     # install
scoop update den          # upgrade
scoop uninstall den       # uninstall
```

The bucket is the `bucket/` folder of [lukaszgard/homebrew-den](https://github.com/lukaszgard/homebrew-den),
the repository that is also den's Homebrew tap; every release updates it.

### winget (Windows)

```powershell
winget install lukaszgard.den     # install
winget upgrade lukaszgard.den     # upgrade
winget uninstall lukaszgard.den   # uninstall
```

Each release opens a pull request into Microsoft's
[winget-pkgs](https://github.com/microsoft/winget-pkgs) repository, and winget offers the
version once Microsoft has merged it: usually within a few days, and until then winget
installs the previous one.

### Linux packages

The `.deb`, `.rpm`, `.apk` and Arch packages are on every release page, next to the
archives, and listed in its `checksums.txt`. Their names carry no version, so
`releases/latest/download/den_linux_<arch>.<ext>` always serves the newest. They install
`den` into `/usr/bin`, the bash, zsh and fish completions, and the annotated `den.yaml`
and the README into `/usr/share/doc/den`.

To check one before installing it:

```sh
curl -fsSLO https://github.com/lukaszgard/den/releases/latest/download/den_linux_amd64.deb
curl -fsSLO https://github.com/lukaszgard/den/releases/latest/download/checksums.txt
sha256sum --ignore-missing -c checksums.txt
```

**There is no apt or dnf repository**: `apt upgrade` and `dnf upgrade` do not know den.
To upgrade, install the newer package with the same command; it replaces the one
installed. The Updates pane says when there is one, and gives the command for Debian and
Fedora.

The packages are not signed, which is why Alpine needs `--allow-untrusted`.

| Distribution | Uninstall |
|--------------|-----------|
| Debian, Ubuntu | `sudo apt remove den` |
| Fedora, RHEL | `sudo dnf remove den` |
| Arch | `sudo pacman -R den` |
| Alpine | `sudo apk del den` |

## The install scripts

**macOS / Linux:**

```sh
curl -fsSL https://github.com/lukaszgard/den/releases/latest/download/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://github.com/lukaszgard/den/releases/latest/download/install.ps1 | iex
```

A specific version, in another folder:

```sh
curl -fsSL https://github.com/lukaszgard/den/releases/latest/download/install.sh | sh -s -- --version v1.0.0 --dir /usr/local/bin
```

```powershell
$env:DEN_VERSION = "v1.0.0"
$env:DEN_INSTALL_DIR = "C:\Tools\den"
irm https://github.com/lukaszgard/den/releases/latest/download/install.ps1 | iex
```

Then check what the rest of your setup needs and write a first config, as above.

## Options

`| sh` and `| iex` read the script from a pipe, so Windows takes its options from the
environment only; `install.sh` takes a flag or the same variable.

| Flag (`install.sh`) | Variable | Default | Meaning |
|---------------------|----------|---------|---------|
| `--version vX.Y.Z` | `DEN_VERSION` | the latest release | The release to install; the `v` is optional. |
| `--dir DIR` | `DEN_INSTALL_DIR` | `~/.local/bin`, on Windows `%LOCALAPPDATA%\Programs\den` | Where `den` goes; created when missing. |
| `--profile NAME` | `AWS_PROFILE` | the default profile | The AWS profile that reads an S3 mirror; unused for GitHub. |
| — | `DEN_INSTALL_BASE` | GitHub Releases | A mirror of the releases, laid out as `latest.json` and `<version>/<files>`. An `s3://` location goes through `aws`; an `https://` one through `curl` or `Invoke-WebRequest`. |
| — | `DEN_AWS_REGION` | `eu-central-1` | The mirror bucket's region. |

`install.ps1` also takes `-Version`, `-Dir` and `-Profile` when you save it and run it
as a file.

## What the script does

1. Finds the OS and CPU: macOS or Linux on amd64 or arm64. Under Rosetta it picks arm64.
2. Reads `latest.json` for the newest version, unless you named one.
3. Downloads `den_<version>_<os>_<arch>.tar.gz` (`.zip` on Windows) and the release's
   `checksums.txt` into a temporary folder.
4. Checks the archive's SHA-256 against `checksums.txt`. A mismatch, or an archive the
   list does not name, stops the install before anything is written.
5. Extracts `den` (`den.exe`) and puts it in the folder. On macOS and Linux it is copied
   next to the target and renamed over it, so a den that is running is replaced
   atomically. On Windows the old `den.exe` is renamed to `den.exe.old` first, because
   Windows will not overwrite a running program; the old file is deleted straight away,
   or on the next run when den is still running.
6. Prints `den --version`.
7. Tells you how to put the folder on your `PATH` when it is not there (on Windows it
   adds the folder to your user `PATH` itself), and warns when another `den` earlier on
   `PATH` would shadow the new one.

Nothing else is changed: no package manager runs, and nothing is written outside the
folder, the temporary folder and, on Windows, the user `PATH`.

## Prerequisites

- `curl`, `tar` and `sha256sum` or `shasum` on macOS and Linux; they ship with the system.
- PowerShell 5.1 or 7 on Windows.
- Only for an S3 mirror: the AWS CLI v2, a profile with `s3:GetObject` on the mirror, and a
  live login (`aws sso login --profile <name>`).

## Read the script first

Piping a download into a shell runs it unseen. Read it first:

```sh
curl -fsSL https://github.com/lukaszgard/den/releases/latest/download/install.sh | less
```

or save it, read it and run it:

```sh
curl -fsSL -o install.sh https://github.com/lukaszgard/den/releases/latest/download/install.sh
sh install.sh --dir ~/bin
```

The sources are `scripts/install.sh` and `scripts/install.ps1` in this repository.

## Install by hand

Download the archive for your platform from the
[Releases](https://github.com/lukaszgard/den/releases) page, or with `curl`:

```sh
curl -fsSLO https://github.com/lukaszgard/den/releases/download/v1.0.0/den_1.0.0_darwin_arm64.tar.gz
curl -fsSLO https://github.com/lukaszgard/den/releases/download/v1.0.0/checksums.txt
grep darwin_arm64 checksums.txt | shasum -a 256 -c -
tar -xzf den_1.0.0_darwin_arm64.tar.gz den
mv den ~/.local/bin/den
den --version
```

| OS | Archive |
|----|---------|
| macOS | `den_<version>_darwin_<arm64 or amd64>.tar.gz` |
| Linux | `den_<version>_linux_<arm64 or amd64>.tar.gz` |
| Windows | `den_<version>_windows_<arm64 or amd64>.zip` |

On Windows, unzip `den.exe` into a folder on your `PATH`. The version has no `v` in
the archive name. On macOS, an archive downloaded with a browser needs its quarantine
flag cleared first (see [Gatekeeper](#homebrew-macos-and-linux)).

## Build from source

Building needs the Go toolchain named in `go.mod`; an older `go` (1.21 or newer)
downloads it by itself. From a checkout:

```sh
git clone https://github.com/lukaszgard/den.git
cd den
go install ./cmd/den
```

Without a checkout: `go install github.com/lukaszgard/den/cmd/den@latest`. `make install`
builds into `~/.local/bin` instead of `$(go env GOPATH)/bin`.

## Uninstall

A den a package manager installed is uninstalled by it: see
[Package managers](#package-managers). Otherwise delete the binary and, if you want
them gone, den's own files.

```sh
rm ~/.local/bin/den
rm -rf ~/.config/den        # den.yaml, VPN settings, runbooks: your own files (`den paths` lists them)
rm -rf ~/.local/state/den ~/.local/share/den   # run history, runbook sources
```

On Windows, delete `%LOCALAPPDATA%\Programs\den` and remove that folder from your user
`PATH` (Settings, System, About, Advanced system settings, Environment Variables).

## Troubleshooting

- **`ExpiredToken`, or "Unable to locate credentials"** (an S3 mirror): the SSO login has
  expired. Run `aws sso login --profile <name>` and try again.
- **`AccessDenied` or a 403 from `aws s3 cp`** (an S3 mirror): the profile cannot read the
  bucket. It needs `s3:GetObject` on the mirror. Try another profile with `--profile`.
- **"checksum mismatch"**: the download is damaged or was altered. Nothing is installed;
  run the command again, and report it when it repeats.
- **`den` is not found after the install**: the folder is not on your `PATH`. The script
  printed the line to add to your shell's startup file; open a new terminal after adding it.
- **`den --version` shows an older version**: another `den` earlier on `PATH` shadows
  the new one. The script names it; remove it or put the install folder first.
- **Windows: `den` is not recognised**: the user `PATH` change reaches terminals opened
  afterwards. Close the terminal and open a new one.
- **"this is Windows"** in Git Bash, MSYS or Cygwin: use `install.ps1` from PowerShell.
  Inside WSL, `install.sh` installs the Linux build.
- **The one-liner says the object does not exist**: the scripts are published by a
  release. A release from before they existed has none; install by hand.
- **macOS: "den is damaged and can't be opened"**: the binary carries the quarantine
  flag of a browser download. `xattr -d com.apple.quarantine den` clears it; the
  Homebrew cask does that for you.
- **Homebrew on Linux will not install den**: casks install on Linux from Homebrew 4.5
  on. Run `brew update` and try again.
- **winget does not find den, or installs an older one**: the release reaches winget once
  Microsoft merges its pull request into winget-pkgs. Use Scoop or `install.ps1` meanwhile.
- **`den update install` says a package manager installed this den**: it did, and it
  upgrades den; run the command den names. See [Updates](../updates/README.md).
