// Package sops reads and edits SOPS-encrypted files through the sops CLI.
// sops finds the key (KMS, age, PGP) in the file's own metadata, so den only
// supplies the AWS profile a KMS key needs.
package sops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lukaszgard/den/internal/config"
	"github.com/lukaszgard/den/internal/platform"
	"github.com/lukaszgard/den/internal/secrets"
)

// readTimeout bounds a decrypt. KMS normally answers in well under a second;
// a hang usually means a PGP key waiting on a pinentry den cannot show.
const readTimeout = 30 * time.Second

// maxErrLen caps the sops error shown in the pane.
const maxErrLen = 300

// Item is one SOPS-encrypted file.
type Item struct {
	spec config.SOPSSecretSpec
	path string             // spec.File with ~ expanded
	aws  *secrets.AWSLogins // checks the AWS profile of a KMS key; nil skips the check

	// memo is the file's key metadata as last read. Probe runs on the UI
	// goroutine and in the pane's background re-check, hence the lock.
	mu       sync.Mutex
	memo     keyMemo
	keyReads int // how often the file was parsed
}

// keyMemo remembers readMasterKeys for one state of the file.
type keyMemo struct {
	read      bool
	size      int64
	mod       time.Time
	keys      masterKeys
	found, ok bool
}

var (
	_ secrets.Item         = (*Item)(nil)
	_ secrets.Editor       = (*Item)(nil)
	_ secrets.Viewer       = (*Item)(nil)
	_ secrets.AWSUser      = (*Item)(nil)
	_ secrets.Profiled     = (*Item)(nil)
	_ secrets.Regioned     = (*Item)(nil)
	_ secrets.Keyed        = (*Item)(nil)
	_ secrets.GitTracked   = (*Item)(nil)
	_ secrets.GitVersioned = (*Item)(nil)
)

// New builds an item from its config entry. aws is the config's shared view
// of the AWS logins, used to check aws_profile; nil skips that check.
func New(spec config.SOPSSecretSpec, aws *secrets.AWSLogins) *Item {
	return &Item{spec: spec, path: platform.ExpandHome(spec.File), aws: aws}
}

func (it *Item) Name() string        { return it.spec.Name }
func (it *Item) Description() string { return it.spec.Description }
func (it *Item) Provider() string    { return "sops" }
func (it *Item) Location() string    { return it.spec.File }
func (it *Item) AutoReveal() bool    { return it.spec.AutoReveal }

// TreeView reports whether the values open as a tree. providers.Items has
// already filled an empty view from secrets.view, so empty here means tree.
func (it *Item) TreeView() bool { return it.spec.View != config.SecretViewFlat }

func (it *Item) Details() []secrets.Detail {
	profile := it.spec.AWSProfile
	if profile == "" {
		profile = "(inherited from the environment)"
	}
	d := []secrets.Detail{
		{Label: "File", Value: it.spec.File},
		{Label: "AWS profile", Value: profile},
	}
	if it.spec.AWSRegion != "" {
		d = append(d, secrets.Detail{Label: "AWS region", Value: it.spec.AWSRegion})
	}
	return d
}

// GitFile is the file, for following it in its git working copy.
func (it *Item) GitFile() (string, config.SecretGitSpec) {
	if it.spec.Git == nil {
		return it.path, config.SecretGitSpec{}
	}
	return it.path, *it.spec.Git
}

// Tools is what den doctor checks for this item: sops, and gpg when a PGP
// key is the only way into the file.
func (it *Item) Tools() []string {
	k, found, ok := it.masterKeys()
	if ok && found && len(k.PGP) > 0 && len(k.Age)+len(k.KMS)+len(k.Other) == 0 {
		return []string{"sops", "gpg"}
	}
	return []string{"sops"}
}

// Probe checks that sops is installed, the file exists, and that one of the
// keys the file is encrypted to is usable here: an AWS profile with a live
// SSO login for KMS, a matching age key, a PGP secret key in the keyring.
// It reads the file's plaintext metadata only. Failures only a decrypt can
// find (KMS permissions, a revoked key) are left to Read.
func (it *Item) Probe() secrets.Status {
	if _, err := exec.LookPath("sops"); err != nil {
		return secrets.NotInstalled("sops")
	}
	fi, err := os.Stat(it.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return secrets.Status{Reason: "file not found"}
		}
		return secrets.Status{Reason: err.Error()}
	}
	return it.statusOf(it.keysOf(fi))
}

// statusOf is Probe's verdict on a version of the file whose key metadata
// is keys: found false when it has none, ok false when den cannot parse it.
func (it *Item) statusOf(keys masterKeys, found, ok bool) secrets.Status {
	if ok {
		if !found {
			return secrets.Status{Reason: "not encrypted with sops (no sops metadata in the file)"}
		}
		reason, missing := it.keyProblem(keys)
		switch {
		case missing != "":
			return secrets.NotInstalled(missing)
		case reason != "":
			return secrets.Status{Reason: reason}
		}
		return secrets.Status{Ready: true}
	}
	// A file den cannot parse is left to sops; only the profile is checked.
	if reason := it.aws.Check(it.spec.AWSProfile, time.Now()); reason != "" {
		return secrets.Status{Reason: reason}
	}
	return secrets.Status{Ready: true}
}

// ProbeBlob is Probe of blob, the file as another git branch has it: the
// branch may be encrypted to keys the working copy is not.
func (it *Item) ProbeBlob(blob []byte) secrets.Status {
	if _, err := exec.LookPath("sops"); err != nil {
		return secrets.NotInstalled("sops")
	}
	return it.statusOf(parseMasterKeys(it.path, blob))
}

// KeysAdded names, one per line, each key blob's metadata sends sops to that
// base's does not: a new KMS key, role or profile, a Vault, an Azure vault, a
// GCP key. Whoever can push a branch decides those, and decrypting hands
// them the person's credentials (hc_vault sends VAULT_TOKEN to the address
// the file names), so the pane asks first. base is nil when the base branch
// does not have the file; then every such key is new.
func (it *Item) KeysAdded(base, blob []byte) []string {
	keys, found, ok := parseMasterKeys(it.path, blob)
	switch {
	case !ok:
		return []string{"key metadata den cannot read, so cannot check"}
	case !found:
		return nil // sops refuses a file without metadata: it asks no one
	}
	var have []string
	if base != nil {
		old, _, _ := parseMasterKeys(it.path, base)
		have = old.remoteKeys()
	}
	var added []string
	for _, k := range keys.remoteKeys() {
		if !slices.Contains(have, k) && !slices.Contains(added, k) {
			added = append(added, k)
		}
	}
	return added
}

// UsesAWS reports whether an AWS login decides if the file can be read: it
// has a KMS key, or den cannot read its keys and checks aws_profile alone.
func (it *Item) UsesAWS() bool {
	keys, _, ok := it.masterKeys()
	if !ok {
		return it.spec.AWSProfile != ""
	}
	return len(keys.KMS) > 0
}

// Profile is aws_profile, or "env" for a KMS key read with the profile the
// environment sets; "" for a file only age or PGP open.
func (it *Item) Profile() string {
	switch {
	case it.spec.AWSProfile != "":
		return it.spec.AWSProfile
	case it.UsesAWS():
		return "env"
	}
	return ""
}

// Region is aws_region; "" leaves it to the profile.
func (it *Item) Region() string { return it.spec.AWSRegion }

// Keys are the kinds of key the file is encrypted to, as sops names them:
// age, pgp, kms, then the backends den cannot check. nil when the file is
// not there or its metadata cannot be read.
func (it *Item) Keys() []string {
	k, found, ok := it.masterKeys()
	if !ok || !found {
		return nil
	}
	var out []string
	for _, b := range []struct {
		name string
		n    int
	}{{"age", len(k.Age)}, {"pgp", len(k.PGP)}, {"kms", len(k.KMS)}} {
		if b.n > 0 {
			out = append(out, b.name)
		}
	}
	return append(out, k.Other...)
}

// masterKeys is the key metadata of the file as it is now.
func (it *Item) masterKeys() (keys masterKeys, found, ok bool) {
	fi, err := os.Stat(it.path)
	if err != nil {
		return masterKeys{}, false, false
	}
	return it.keysOf(fi)
}

// keysOf is readMasterKeys, remembered for as long as the file keeps the
// size and mod time of fi. Probing again after an AWS login then costs a
// stat instead of parsing the whole document, and what is kept per file is
// its key IDs, never its content.
func (it *Item) keysOf(fi os.FileInfo) (keys masterKeys, found, ok bool) {
	it.mu.Lock()
	defer it.mu.Unlock()
	if m := it.memo; m.read && m.size == fi.Size() && m.mod.Equal(fi.ModTime()) {
		return m.keys, m.found, m.ok
	}
	keys, found, ok = readMasterKeys(it.path)
	it.memo = keyMemo{read: true, size: fi.Size(), mod: fi.ModTime(), keys: keys, found: found, ok: ok}
	it.keyReads++
	return keys, found, ok
}

// Read decrypts the file to JSON on stdout and flattens it. The plaintext only
// ever lives in this process's memory: nothing is written to disk.
func (it *Item) Read(ctx context.Context) ([]secrets.Field, error) {
	return it.decrypt(ctx, nil, "--decrypt", "--output-type", "json", it.path)
}

// useStdin is whether sops can read ciphertext from /dev/stdin; Windows has
// none, so ReadBlob goes through a private temp file there.
var useStdin = runtime.GOOS != "windows"

// ReadBlob decrypts blob, the file as another git branch has it. sops reads
// the ciphertext from stdin and takes the format from the file's own name
// (--filename-override, sops 3.9), so nothing is checked out and the
// plaintext, as with Read, never touches the disk.
func (it *Item) ReadBlob(ctx context.Context, blob []byte) ([]secrets.Field, error) {
	if useStdin {
		return it.decrypt(ctx, bytes.NewReader(blob), "decrypt", "--filename-override", it.path, "--output-type", "json", "/dev/stdin")
	}
	dir, err := os.MkdirTemp("", "den-sops-") // 0700: the ciphertext is the team's, not everyone's
	if err != nil {
		return nil, fmt.Errorf("sops: %w", err)
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "ciphertext")
	if err := os.WriteFile(file, blob, 0o600); err != nil {
		return nil, fmt.Errorf("sops: %w", err)
	}
	return it.decrypt(ctx, nil, "decrypt", "--filename-override", it.path, "--output-type", "json", file)
}

// decrypt runs sops with args, which print the document as JSON, and
// flattens it.
func (it *Item) decrypt(ctx context.Context, stdin io.Reader, args ...string) ([]secrets.Field, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sops", args...)
	cmd.Env = it.env()
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	plain := stdout.Bytes()
	defer clear(plain) // best effort: don't leave the whole document in the heap
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("sops: timed out after %s", readTimeout)
		}
		if msg := oneLine(stderr.String()); msg != "" {
			return nil, fmt.Errorf("sops: %s", msg)
		}
		return nil, fmt.Errorf("sops: %w", err)
	}
	fields, err := secrets.FlattenJSON(plain)
	if err != nil {
		// The decoder error can quote a character of the plaintext; keep it out.
		return nil, errors.New("sops: decrypted output is not valid JSON")
	}
	return fields, nil
}

// EditCmd opens the file in $EDITOR through sops, which decrypts to a private
// temp file, waits for the editor and re-encrypts on save.
func (it *Item) EditCmd() *exec.Cmd {
	cmd := exec.Command("sops", "edit", it.path)
	cmd.Env = it.env()
	return cmd
}

// exitUnchanged is sops' exit status when the editor closed without changes.
const exitUnchanged = 200

func (it *Item) EditResult(err error) (bool, error) {
	if err == nil {
		return true, nil
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == exitUnchanged {
		return false, nil
	}
	return false, fmt.Errorf("sops edit: %w", err)
}

func (it *Item) env() []string {
	env := os.Environ()
	if it.spec.AWSProfile != "" {
		env = append(env, "AWS_PROFILE="+it.spec.AWSProfile)
	}
	if it.spec.AWSRegion != "" {
		env = append(env, "AWS_REGION="+it.spec.AWSRegion)
	}
	return env
}

// oneLine collapses sops' multi-line error into one line for the pane. The
// useful part (e.g. an expired SSO token) is usually at the end, so the
// whole message is kept up to maxErrLen.
func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxErrLen {
		s = string(r[:maxErrLen-1]) + "…"
	}
	return s
}
