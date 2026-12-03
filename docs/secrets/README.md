# Secrets

![secrets.gif](secrets.gif)

## What it is

The Secrets pane opens secrets without leaving den. Four providers are supported:

- **[SOPS](https://github.com/getsops/sops):** den decrypts the file through the
  `sops` CLI. You can browse its keys, laid out like the YAML file itself, reveal
  or copy one value, or edit the file in `$EDITOR`. SOPS re-encrypts the file when
  you save. For a file in a git working copy, den also shows whether a teammate
  pushed a newer version, and updates it for you ([Files in git](#files-in-git-sops)).
- **[AWS Secrets Manager](#aws-secrets-manager):** den reads the secret with the AWS
  SDK as your profile. It is read-only.
- **[KeePassXC](#keepassxc):** den reads an entry of a `.kdbx` database through
  `keepassxc-cli`, asking you for the master password. It is read-only.
- **[HashiCorp Vault](#hashicorp-vault):** den reads KV v1/v2 secrets through the
  `vault` CLI with your own token, and `L` runs your login command (OIDC and so
  on). It is read-only.

For SOPS, it replaces this shell step:

```bash
AWS_PROFILE=acme-dev sops edit ~/repos/infra/secrets/eu-staging.enc.yaml
```

What den does and doesn't do with your secrets:

- **`den.yaml` holds references only.** It contains file paths, secret IDs and AWS
  profiles, never values, so the file stays safe to commit.
- **Decrypted values stay in memory.** They are never written to disk, the Logs
  pane, the log file or a command line.
- **Values are masked by default.** Only the selected row can be revealed, and moving
  the cursor hides it again. `a` reveals every value, and `auto_reveal: true` makes a
  secret open that way. Use it only where nobody can see your screen: the values are
  shown on screen, and in any screen share or recording.
- **Values are dropped when you leave.** `Esc`, `←`, `Tab` or switching panes drops
  the decrypted values. Opening the secret again reads it again.
- **Copies are cleared after 30 s.** `y` copies a value and clears the clipboard 30 s
  later, unless you've copied something else since. If den quits before then, the
  clipboard isn't cleared. Where there is no system clipboard (over SSH, a Linux
  machine without `xclip`/`wl-copy`) the copy goes to the terminal (OSC 52), which den
  cannot read back: that clear empties the clipboard without checking what is on it.
- **den stores no keys, and passwords only when you ask it to.** sops finds the
  key (AWS KMS, age, PGP) from the file's own metadata, and den only exports the
  AWS profile a KMS key needs. Secrets Manager uses your existing AWS login for
  that profile. Vault uses the token your `vault login` left (`~/.vault-token`,
  `VAULT_TOKEN` or a token helper). A KeePass master password is the one exception, because there's
  no login session to reuse. den asks for it and sends it to `keepassxc-cli` on
  stdin, and keeps it only if the entry sets `remember_password`
  ([details](#the-master-password)).

## Configuration (`den.yaml`)

Secrets are grouped by provider: `sops`, `aws_secretsmanager`, `keepassxc` and
`vault`. Any other group, for example `aws_ssm:`, is rejected at load time with a clear error instead of
being ignored. Names must be unique across all groups.

### Tree or flat view

A secret with nested values (a SOPS file, a JSON secret in Secrets Manager or
Vault) opens as a tree, indented like the YAML it came from, or as a flat list
with one dotted key per value:

```
tree (default)                          flat
  cicd-database-secret:                   cicd-database-secret.password    ••••••••
    password: ••••••••                    client.aacn.apiKey               ••••••••
  client.aacn:                            client.aacn.basicauth.clientId   ••••••••
    apiKey:             ••••••••          hosts[0]                         ••••••••
    basicauth.clientId: ••••••••
  hosts:
    - ••••••••
```

The tree keeps keys that contain dots (`client.aacn`, `basicauth.clientId`) apart
from real nesting, which the flat list can't show. Parent keys are headings: the
cursor moves over values only, so `r`, `y` and `/` work the same in both views.

```yaml
secrets:
  view: tree                             # every secret: tree (default) or flat
  sops:
    - name: "Legacy env file"
      file: ./secrets/dev.enc.env
      view: flat                         # this one opens flat
```

| Key                  | Required | Description                                                       |
|----------------------|----------|-------------------------------------------------------------------|
| `secrets.view`       | no       | `tree` (default) or `flat`, for every secret that doesn't set its own. |
| `view` (on a secret) | no       | `tree` or `flat` for this secret: SOPS, Secrets Manager and Vault. KeePassXC entries have no nesting and always open flat. |

`t` switches the open secret between the two views. Closing and opening it again
starts from the config.

### SOPS

```yaml
secrets:
  sops:
    - name: "EU STAGING"
      description: "App secrets for EU STAGING"
      file: ~/repos/infra/secrets/eu-staging.enc.yaml
      aws_profile: "acme-dev"
      aws_region: "eu-central-1"
      auto_reveal: true                  # values start in clear

    - name: "Local dev"
      file: ./secrets/dev.enc.env        # age or PGP: no AWS settings needed

    - name: "EU PROD"
      file: ~/repos/infra/secrets/eu-prod.enc.yaml
      aws_profile: "acme-prod"
      git:                               # only to override what den finds by itself
        branch: main                     # compare with main's upstream, whatever is checked out
```

| Key           | Required | Description                                                                  |
|---------------|----------|------------------------------------------------------------------------------|
| `name`        | yes      | Shown in the pane. Unique across all groups.                                 |
| `description` | no       | Shown in the list and in the box under it.                                   |
| `file`        | yes      | The encrypted file. `~` is expanded. YAML, JSON, dotenv and INI all work.    |
| `aws_profile` | no       | Exported as `AWS_PROFILE` for KMS keys. Without it, sops uses your current environment. |
| `aws_region`  | no       | Exported as `AWS_REGION`.                                                    |
| `auto_reveal` | no       | `true` shows every value in clear when the secret opens. Default `false` (masked). `a` toggles it at runtime. |
| `view`        | no       | `tree` or `flat` ([above](#tree-or-flat-view)). Default: `secrets.view`, else `tree`. `t` toggles it at runtime. |
| `git.branch`  | no       | For a file in a git working copy: the branch whose upstream the file is compared with and updated from, whatever branch is checked out, and the base [other branches](#a-file-on-another-branch-sops) are marked against. Default: the branch checked out. [Files in git](#files-in-git-sops). |
| `git.check`   | no       | `false` shows no git state and offers no `f`, `u` or `b` for this file. Default `true`. |

A file in a git working copy needs no `git:` block: den finds the repository, the
branch and its upstream by itself.

Keys are shown in the file's own order, nested as in the file, or as dotted paths
(`db.password`, `hosts[0]`) in the flat view.

### AWS Secrets Manager

```yaml
secrets:
  aws_secretsmanager:
    - name: "Orders API key - staging"
      description: "API client private key"
      secret_id: "/acme/orders/staging/api-key"
      aws_profile: "acme-dev"
      aws_region: "eu-central-1"
      version_stage: "AWSCURRENT"
      auto_reveal: false
```

| Key             | Required | Description                                                              |
|-----------------|----------|--------------------------------------------------------------------------|
| `name`          | yes      | Shown in the pane. Unique across all groups.                             |
| `description`   | no       | Shown in the list and in the box under it.                               |
| `secret_id`     | yes      | The secret's name, or its full ARN. Use the ARN for a secret in another account. |
| `aws_profile`   | no       | Profile the SDK reads as. Without it, the default credential chain.      |
| `aws_region`    | no       | Region of the secret. Without it, the profile's region.                  |
| `version_stage` | no       | `AWSCURRENT` (default), `AWSPREVIOUS` or a custom staging label.         |
| `auto_reveal`   | no       | As for SOPS.                                                             |
| `view`          | no       | As for SOPS.                                                             |

A JSON object or array secret is shown like a SOPS file, as a tree or dotted
keys, for example `client_id` and `private_key`. Any other string shows as a single `value` row, and
a binary secret as `value (base64)`. A multi-line value (a PEM key) is shown on
one row with `⏎` marking the line breaks. `y` copies the original, line breaks
included.

The identity behind `aws_profile` needs `secretsmanager:GetSecretValue` on the
secret, plus `kms:Decrypt` if it's encrypted with a customer-managed KMS key. If
it's missing, opening the secret shows AWS's own reason, for example
`AccessDeniedException: … because no identity-based policy allows the
secretsmanager:GetSecretValue action`, and the item turns red.

The provider is read-only: `e` shows "editing is not supported".

### KeePassXC

```yaml
secrets:
  keepassxc:
    - name: "Jenkins service account"
      description: "CI login"
      database: ~/secrets/team.kdbx
      entry: "CI/Jenkins"
      key_file: ~/.keys/team.key
      attributes: [UserName, Password, URL, Notes]
      totp: true
      remember_password: 10m
      auto_reveal: false

    - name: "AMS"                        # pick from every entry under a group
      database: ~/secrets/team.kdbx
      group: "AppointmentManagement360"
      remember_password: 10m

    - name: "Team vault"                 # pick from every entry in the database
      database: ~/secrets/team.kdbx
```

| Key                 | Required | Description                                                          |
|---------------------|----------|----------------------------------------------------------------------|
| `name`              | yes      | Shown in the pane. Unique across all groups.                         |
| `description`       | no       | Shown in the list and in the box under it.                           |
| `database`          | yes      | The `.kdbx` file. `~` is expanded.                                   |
| `entry`             | no       | One entry, by its path in the database: `Group/Sub/Title`, leaving out the root group. Without it, den lists entries to pick from. |
| `group`             | no       | With no `entry`: list only the entries under this group, including subgroups. Can't be combined with `entry`. |
| `key_file`          | no       | Key file used together with (or instead of) the master password.     |
| `no_password`       | no       | `true` for a database opened by `key_file` alone. den never prompts. Needs `key_file`. |
| `attributes`        | no       | Attributes to show, in order. Default `UserName`, `Password`, `URL`, `Notes`. Custom attributes work too. |
| `totp`              | no       | `true` adds a `TOTP` row with the current code.                      |
| `remember_password` | no       | How long den keeps the master password, e.g. `10m`. Unset means asked on every open. |
| `cli_path`          | no       | Path to `keepassxc-cli`. By default den looks on `PATH`, then in `/Applications/KeePassXC.app` on macOS. |
| `auto_reveal`       | no       | As for SOPS.                                                         |

#### Picking an entry

With `entry` set, opening the item shows that entry. Without it, opening the
item (and typing the master password) lists entry paths:

- the whole database, or everything under `group`
- groups, empty groups and the Recycle Bin are left out

`/` searches the list by path, and `Enter` opens an entry's fields. From an
entry, `Esc` goes back to the list and drops that entry's values. `Esc` on the
list closes the database.

To find an entry's path for `entry`, open the database in the KeePassXC app, or
list every path (it asks for the master password):

```bash
keepassxc-cli ls -R -f ~/secrets/team.kdbx
# on macOS, if keepassxc-cli isn't on PATH:
/Applications/KeePassXC.app/Contents/MacOS/keepassxc-cli ls -R -f ~/secrets/team.kdbx
```

Lines ending in `/` are groups. The other lines are entries.

A multi-line value such as Notes shows on one row with `⏎` marking the line
breaks, and `y` copies it with the line breaks. The provider is read-only: `e`
shows "editing is not supported".

#### The master password

`keepassxc-cli` has no login session to reuse, so every read needs the master
password:

- **Asking.** Opening the entry shows a masked password field in the pane.
  `Enter` unlocks and `Esc` cancels. Every key is typed into the field, `q` and
  `h` included. A wrong password shows "wrong password — try again" and asks
  again. It doesn't turn the entry red.
- **Handing it over.** The password goes to `keepassxc-cli` on stdin only, never
  as a command-line argument (which other users can see with `ps`) or an
  environment variable.
- **Without `remember_password`.** For a single `entry`, den drops the password
  as soon as the read finishes, and asks again on the next open. While you're
  picking from a list, den keeps the password until you close the database
  (`Esc` on the list, or leaving the pane), so each entry doesn't ask again.
  Then it's dropped.
- **With `remember_password: 10m`.** den keeps the password in its own memory for
  10 minutes. Every entry in the same database (with the same key file) opens
  without asking during that time. When the time is up it's forgotten.
- **Forgetting it early.** `l` forgets every remembered password at once, and
  quitting den forgets them too.

"Drops" and "forgets" mean den clears its own copy of the bytes. Like any Go
program, den can't guarantee that no other copy lingers in memory until the
garbage collector reuses it. If that matters to you, leave `remember_password`
unset.

Each `keepassxc-cli` call re-derives the database key, which is slow on purpose
(about a second with the default settings). A read is one call, or one per
attribute when a value spans several lines, so an entry with a multi-line Notes
takes a few seconds to open.

### HashiCorp Vault

```yaml
secrets:
  vault:
    - name: "Grafana admin"
      description: "Shared Grafana login"
      address: "https://vault.example.com"
      namespace: "team-a"
      mount: "secret"
      path: "grafana/admin"
      field: "password"
      login: "vault login -method=oidc"

    - name: "AMS apps"                   # pick from every secret under a folder
      address: "https://vault.example.com"
      path: "apps/ams/"
      login: "vault login -method=oidc"
```

| Key           | Required | Description                                                          |
|---------------|----------|----------------------------------------------------------------------|
| `name`        | yes      | Shown in the pane. Unique across all groups.                         |
| `description` | no       | Shown in the list and in the box under it.                           |
| `address`     | no       | Exported as `VAULT_ADDR`. Without it, your environment's is used.    |
| `namespace`   | no       | Exported as `VAULT_NAMESPACE` (Vault Enterprise / HCP).              |
| `ca_cert`     | no       | Exported as `VAULT_CACERT`, for a server with a private CA. `~` is expanded. |
| `mount`       | no       | The KV secrets engine's mount. Default `secret`.                     |
| `path`        | yes      | The secret's path under the mount. A path ending in `/` is a folder, and den lists every secret under it, subfolders included, to pick from. |
| `field`       | no       | Show only this key (and anything nested under it). One secret only.  |
| `version`     | no       | A KV v2 version number. The latest when unset. One secret only.      |
| `login`       | no       | Shell command `L` runs to log in, e.g. `vault login -method=oidc`.   |
| `cli_path`    | no       | Path to `vault`. By default den uses the one on `PATH`.              |
| `auto_reveal` | no       | As for SOPS.                                                         |
| `view`        | no       | As for SOPS.                                                         |

den runs `vault kv get -format=json -mount=<mount> <path>` and shows the
secret's data as keys. It works for KV v1 and v2, and v2 metadata is left out.
Nested JSON values are shown like a SOPS file. A value stored as a JSON
string stays one string.

A folder is listed with `vault kv list`, one call per subfolder. The list shows
full paths (`apps/ams/kafka/e2e`), sorted, with the same search, `Enter` and
`Esc` as KeePassXC. den stops after 500 secrets or 10 levels deep and says so
next to the count. Point `path` at a smaller folder if you hit that.

The provider is read-only: `e` shows "editing is not supported".

#### Logging in

den never handles Vault credentials. The `vault` CLI finds your token in
`VAULT_TOKEN`, `~/.vault-token` (written by `vault login`) or a configured
`token_helper`:

- **No token at all.** The status shows `vault login required`, with
  `— L to log in` when `login` is set.
- **`L`.** Hands the terminal to the `login` command, run through `sh -c` with
  the entry's `VAULT_ADDR`, `VAULT_NAMESPACE` and `VAULT_CACERT`. For
  `-method=oidc` your browser opens. When the command finishes, den re-checks
  every secret's status. If the open secret had failed, den reads it again.
- **A token that has expired, or has no access to the path.** den can't see this
  without calling the server, so it shows up when you open the secret:
  `vault: permission denied — token expired or no access (L to log in)`. The item
  turns red until a read succeeds.

## Prerequisites

- **SOPS: sops 3.9 or newer** on `PATH`: den edits through `sops edit`, which
  sops 3.9 added (older versions still decrypt). `den check-install --for sops`
  checks it and prints the install command for your OS; see also the
  [releases page](https://github.com/getsops/sops/releases). den also checks
  that one of the keys the file is encrypted to is available (below) and says
  which one is missing.
- **SOPS: access to the file's key:**
  - **AWS KMS:** a valid session for `aws_profile`. If SSO has expired, log in from
    the AWS pane. The IAM identity needs `kms:Decrypt` on the key, plus
    `kms:Encrypt` / `kms:GenerateDataKey` to save edits.
  - **age:** `SOPS_AGE_KEY_FILE`, or the default `~/.config/sops/age/keys.txt`.
  - **PGP:** the key in your keyring. A GUI pinentry such as `pinentry-mac` is
    needed if the key has a passphrase, because den can't show a terminal
    pinentry while the TUI is running.
- **SOPS: `$EDITOR`** set for `e`. If it's unset, sops falls back to `vim` / `nano`.
- **SOPS: `git`**, for a file in a git working copy. `den doctor` checks it when one
  of your files is in one; finding the working copy needs no git. A fetch can't ask
  for anything (a passphrase, a password, a new host key), so the remote has to be
  reachable with an SSH agent or a credential helper.
- **AWS Secrets Manager:** a valid session for `aws_profile` (log in from the AWS
  pane) and the IAM permissions above. No extra tools are needed.
- **KeePassXC:** `keepassxc-cli`, which ships with KeePassXC 2.x:
  - **macOS:** installing the app (`brew install --cask keepassxc`) is enough. den
    finds the CLI inside `KeePassXC.app`, even though it isn't on `PATH`.
  - **Linux:** the `keepassxc` package puts `keepassxc-cli` on `PATH`.
  - **Windows:** `keepassxc-cli.exe` is next to `KeePassXC.exe`. Set `cli_path` if
    it isn't on `PATH`.
  - A database protected by a YubiKey challenge-response isn't supported yet.
- **Vault:** the `vault` CLI (`brew install hashicorp/tap/vault`, or a release
  from [developer.hashicorp.com](https://developer.hashicorp.com/vault/install)).
  Version 1.11 or newer, for `-mount`. Your token also needs a policy allowing
  `read` on the secrets, plus `list` for folders.

### Status

The list's STATUS column is worked out without decrypting, or calling AWS or the
Vault server. A long reason is cut there; the details box shows it whole, in a
`Status` row, for the selected secret. It checks, in order:

| Status                                   | Meaning                                                                 |
|------------------------------------------|-------------------------------------------------------------------------|
| `sops not installed`                     | No `sops` on `PATH` (SOPS only)                                         |
| `file not found`                         | `file` doesn't exist (SOPS only)                                        |
| `keepassxc-cli not installed` / `cli_path not found` | No CLI found (KeePassXC only)                               |
| `database not found` / `key file not found` | (KeePassXC only)                                                     |
| `vault not installed` / `cli_path not found` | No `vault` CLI found (Vault only)                                   |
| `vault login required` (`— L to log in`) | No `VAULT_TOKEN`, `~/.vault-token` or `token_helper` (Vault only)       |
| `unknown AWS profile <name>`             | `aws_profile` isn't in the AWS config den reads (`aws.config_path`, default `~/.aws/config`) |
| `SSO login expired — log in from the AWS pane` | `aws_profile` is an SSO profile and its cached login is missing or expired |
| `decrypt failed — enter for details`     | The checks passed but the last read failed, e.g. missing IAM or KMS permissions. It stays red until a read succeeds, or until the AWS login it was read with changes. |
| `ready`                                  | Every check passed                                                      |

Profiles using static keys, `credential_process` or `role_arn` aren't checked
beyond existing, so problems with them show up as `decrypt failed`. The full
error is shown when you open the secret.

#### When the status is refreshed

Every secret is checked when den starts and when the config is reloaded (`R`).
A secret is checked again when you open or edit it, and all of them after an
edit or a Vault login.

Secrets read through an AWS profile (SOPS files with a KMS key, Secrets Manager)
also follow the AWS login by themselves:

- **Log in from the AWS pane or the Connect list** and the secrets waiting for that
  login turn `ready`. There's no need to reload or restart.
- **Log in outside den** (`aws sso login` in another terminal) and they turn
  `ready` within about five seconds, while the Secrets list is on screen.
- **When a login runs out**, they go back to `SSO login expired`, the same way.

This stays cheap with many secrets. den reads `~/.aws/config` and the SSO cache
once for all of them, and only looks at the secrets again when a login, a logout
or an expiry actually happened. Secrets that don't use AWS (age or PGP keys,
KeePassXC, Vault) are left alone, and a SOPS file isn't read again unless it
changed.

## Usage

Select **Secrets** in the left menu and press `→` or `Enter` to focus the list.

| Key     | Action                                                        |
|---------|---------------------------------------------------------------|
| `↑`/`↓` | Move between secrets, or between keys when a secret is open   |
| `Enter` | Open the selected secret and list its keys (values masked)    |
| `/`     | Filter: secrets by name, description or location; in an open secret, keys and values |
| `r`     | Reveal / hide the selected value                              |
| `a`     | Reveal / hide every value                                     |
| `t`     | Switch the open secret between tree and flat view             |
| `y`     | Copy the selected value; the clipboard is cleared after 30 s  |
| `e`     | Edit in `$EDITOR` via `sops edit` (SOPS only)                 |
| `f`     | Fetch the file's upstream and check again (a file in git)     |
| `u`     | Fetch, then fast-forward the branch after asking (a file in git) |
| `b`     | Read the file as another branch has it ([below](#a-file-on-another-branch-sops)); in an open branch, `d` shows only the keys it changed |
| `l`     | Forget every remembered KeePassXC master password             |
| `L`     | Run the selected secret's `login` command (Vault)             |
| `Esc`   | Clear the filter; then close the secret and drop its values   |
| `R`     | Reload the config                                             |
| `h` / `?` | [Shortcuts pop-up](../shortcuts/README.md)                  |

### The list

The list is a table with one row per secret, in the order `den.yaml` gives them.
By default it has these columns:

| Column        | Shows                                                                      |
|---------------|----------------------------------------------------------------------------|
| `STATUS`      | `● ready`, or `✕` and why not ([Status](#status)). A long reason is cut; the details box has all of it. |
| `NAME`        | The secret's `name`, in bold on the selected row                           |
| `TYPE`        | The provider: `sops`, `aws secrets manager`, `keepassxc` or `vault`        |
| `BRANCH`      | For a SOPS file in a git working copy, the branch whose version you see: the one checked out (`main`, or `(detached)`), or `⎇ feat/x` in blue while the file is read as [another branch](#a-file-on-another-branch-sops) |
| `GIT`         | For a SOPS file in a git working copy, its state ([Files in git](#files-in-git-sops)) |
| `PROFILE`     | Whose credentials a read uses: the `aws_profile`, `env` for the profile your environment sets (a KMS key, Secrets Manager), or the Vault server (`address` without its scheme, or `VAULT_ADDR`). Never a credential. |
| `LOCATION`    | The file, secret ID, database entry or Vault path. A long one is cut at its start, so the file name stays. |
| `DESCRIPTION` | The secret's `description`                                                 |

A column with nothing in it is left out: `BRANCH` and `GIT` when no secret is in a
git working copy, `PROFILE` and `DESCRIPTION` when no secret has one. A narrow pane
gives up `DESCRIPTION` first, then `PROFILE`, `TYPE` and `LOCATION`. `STATUS`,
`NAME`, `BRANCH` and `GIT` stay, and `BRANCH` keeps a branch name whole up to 30
characters: a cut one would hide that the values are not your working copy's. On a
wide pane the table spans it: a cell is cut only when the pane is short of room (a
long STATUS reason, a long CHANGED author), and the room left widens the columns
that grow. A list taller than the pane scrolls with the cursor, with `↑ N more` and
`↓ N more` above and below. A click on a row selects it.

#### Choosing the columns

`secrets.columns` lists the columns to show, in their order. Leave it out for the
default list above. It can name more columns than the default has, made of what den
reads anyway:

| Column        | Shows                                                                      |
|---------------|----------------------------------------------------------------------------|
| `REPO`        | The git working copy's folder name (`infra`)                               |
| `UPSTREAM`    | The branch the file is compared with (`origin/main`)                       |
| `REGION`      | The `aws_region` of a SOPS file or a Secrets Manager secret; empty when the profile's is used |
| `KEYS`        | The kinds of key a SOPS file is encrypted to, as sops names them (`age`, `pgp`, `kms`, `gcp_kms`, `azure_kv`, `hc_vault`), or what opens a KeePassXC database (`password`, `key file`). Never a key. |
| `FETCHED`     | When the working copy last fetched (`2h ago`, or `never`)                  |
| `CHANGED`     | When the file last changed and who changed it (`3d ago · Anna`): the newest commit on `HEAD` that touched it, or on the branch shown with `b` |

```yaml
secrets:
  # status, name, type, branch, git, profile, location, description when empty;
  # also repo, upstream, region, keys, fetched and changed.
  columns: [status, name, branch, git, changed, profile, region, location]
```

- `name` is always shown. Left out, it comes first.
- An unknown column, or one listed twice, is ignored with a warning, like an
  unknown panel in `menu_order`. The Config pane and `den config` show it with a
  "did you mean".
- A narrow pane gives columns up in one order, whatever their place in the list:
  `DESCRIPTION`, `FETCHED`, `UPSTREAM`, `REPO`, `REGION`, `KEYS`, `CHANGED`,
  `PROFILE`, `TYPE`, then `LOCATION`. `STATUS`, `NAME`, `BRANCH` and `GIT` stay.
- The `⎇ <branch>` of a file read as another branch always shows: in `BRANCH` if it
  is listed, else after the state in `GIT`, else after the name.
- `KEYS` and `REGION` describe your working copy's file, also while another branch is
  shown; `CHANGED` follows the branch shown.
- `CHANGED` costs one `git log` per file on each git check, so den runs it only when
  the column is listed.
- The filter (`/`) still reads the name, the description and the location only.
- `R` reloads the config, so a changed list applies at once.

The details box under the list shows the selected secret's settings. Its dots
match the toggles in the VPN and Tunnel panes, green when on: **Auto reveal**
for every secret, and **Remember password** for KeePassXC entries.

### Search

`/` opens a search bar at the bottom, the same as in the Connect pane:

- In the list, it matches names, descriptions and locations (file path or
  secret ID).
- In an open secret, it matches key names and values, ignoring case: type a
  host, a token prefix or an account ID to find the key that holds it. What
  matched lights up in yellow, in a key or a revealed value. A row found by its
  value alone stays masked and is tagged `in value`; `r` reveals it. Whoever sees your screen, on a screen share say, sees the query and which
  keys it matched, so they learn that those keys hold what you typed.
- While you type, `↑`/`↓` move through the results. Every other key is text,
  including `j`, `k`, `h` and `q`.
- `Enter` closes the bar and keeps the filter, so `r`, `a`, `y` and `e` act on the
  remaining rows. In the list, `Enter` also opens the secret you picked.
- `Esc` while typing clears the query. When a filter is kept, the first `Esc`
  clears it and the next one closes the secret.

### Editing (SOPS)

`e` works both from the list and from an open file. den hands the terminal to
`sops edit` and comes back when the editor closes. If you saved, the open file
is decrypted again so you see the new values. Closing without changes shows
"no changes".

### Files in git (SOPS)

![secrets-git.gif](secrets-git.gif)

A SOPS file often lives in a git repository the team shares
(`~/repos/infra/secrets/payments-dev.enc.yaml`). A teammate rotates a value and
pushes; until your clone pulls, the old value still opens as `ready`, and you find
out when a login fails. The reverse happens too: after `e` the file is changed in
your clone and still needs a commit and a push.

So for a file in a git working copy, the list's `GIT` column shows where it stands,
apart from `STATUS`: readable and up to date are two different things. `BRANCH`
says which branch that is.

```
   STATUS     NAME           TYPE  BRANCH  GIT              LOCATION
   ─────────────────────────────────────────────────────────────────────────────────
 ▸ ● ready    payments dev   sops  main    ↓ outdated       …s/payments-dev.enc.yaml
   ● ready    payments prod  sops  main    ✓ up to date     …/payments-prod.enc.yaml
   ● ready    billing dev    sops  main    ✎ not committed  …ts/billing-dev.enc.yaml
   ● ready    local env      sops                           …onfig/den/local.enc.env
```

den finds the working copy by looking for `.git` above the file, without running
git. A file outside any repository (`local env` above) has no git status and no git
keys, exactly as before. Everything else needs no configuration either: the branch
is the one checked out and the upstream is its tracking branch.

The comparison is per file, not per repository: den compares the file's content at
`HEAD` with its content on the upstream. A busy repository is nearly always behind,
and a commit that does not touch the file leaves it `up to date`.

| Status          | Meaning                                                               | `u`                    |
|-----------------|-----------------------------------------------------------------------|------------------------|
| `diverged`      | The file changed both in your clone and upstream                      | Refused: an encrypted file can't be merged; resolve it in git |
| `outdated`      | The upstream has a newer version of the file (the details box says how many commits, and the newest) | Fast-forwards, after asking |
| `not committed` | The file is changed in your working tree or index, e.g. after `e`     | A reminder             |
| `not pushed`    | Your commits change the file and the upstream lacks them              | A reminder             |
| `up to date`    | The same content as the upstream, as of the last fetch                |                        |
| `no upstream`   | The branch tracks nothing (or HEAD is detached) and there is no `git.branch` | |
| `check failed`  | git failed, e.g. a fetch with the VPN down; the details box shows git's last line | `f` retries |
| `not in git`    | Inside a repository, but untracked or ignored                         |                        |

The details box shows where the file is and what it is compared with, and how old
that comparison is:

```
Git          infra · main → origin/main · fetched 2h ago
Upstream     2 newer commits · a1b2c3d rotate stripe key (Anna, 3h ago)
```

**When den checks.** The status is worked out offline, from the refs your clone
already has, when the Secrets pane is first shown and again after `e`, `u`, `f` and
a config reload. den never fetches by itself, on a timer or otherwise: `fetched 2h
ago` is the time of the clone's last fetch, whoever made it (den, your shell or your
editor's auto-fetch), and `never fetched` offers `f`. So `not committed`, `not
pushed` and `diverged` show up without the network, and so does `outdated` once
anything fetched.

- **`f`** fetches the upstream of the selected file's repository (that branch only,
  no tags, 30 s at most) and checks every file in that repository again. Ten secrets
  in one repository cost one fetch.
- **`u`** fetches the same way, then, if the file is outdated, asks:

  ```
  Fast-forward infra (main) by 7 commits? This updates the whole branch, not only this file.
  ```

  `y` runs `git merge --ff-only`, checks every secret again and, if the file is open,
  decrypts it again so you see the new values. The status bar says what moved:
  `infra: main a1b2c3d → d4e5f6a (7 commits)`. A file that is already up to date
  only says so.
- **`e` on an outdated file** asks first: editing the old version is how a
  `diverged` file is made. `u` updates first, `e` edits anyway.

**What `u` will and won't do.** den changes your own working copy here, so it only
ever fast-forwards:

- It runs `git merge --ff-only --no-autostash` on the branch checked out. It never
  rebases, makes a merge commit, stashes, resets, checks out, switches branches,
  commits or pushes. It runs `merge`, not `pull`, so your `pull.rebase` doesn't apply.
- It refuses, saying why, when the file is `diverged`, HEAD is detached, a merge,
  rebase, cherry-pick, revert or bisect is in progress, `git.branch` names another
  branch than the one checked out ("you are on feature/x; switch to main to
  update"), or your branch has commits the upstream lacks.
- git itself refuses when the update would overwrite your local changes, and den
  names the files in the way. Nothing changes.

**`git.branch`.** Set it to compare with a branch other than the one checked out:
on `feature/x`, `git.branch: main` still tells you when `main` changed the file.
The upstream is that branch's tracking branch, or `origin/<branch>` when it has none.
`u` only updates it while it is checked out.

Some things to know:

- A fetch runs without a terminal and can't ask for anything: a key with a
  passphrase needs your SSH agent, and HTTPS needs a credential helper. Otherwise
  it shows `check failed` with git's message.
- sops rewrites `lastmodified` and `mac` on every save, so saving without changing a
  value still makes the file `not committed`. The commit subject in the details
  box shows what an upstream change was.
- Git state isn't part of `den mcp` or `--json`.

### A file on another branch (SOPS)

![secrets-branches.gif](secrets-branches.gif)

A team changes its SOPS files through pull requests: a rotated password, a new key.
`git diff` shows nothing useful on an encrypted file, and checking the branch out to
decrypt it disturbs your clone. `b` reads the file as another branch has it, straight
from git's objects, with nothing checked out, and marks what the branch changed.

**The picker.** `b`, on a file in a git working copy, lists the branches of its remote
as your clone last fetched them, newest first:

```
  Branches  payments dev
  secrets/payments-dev.enc.yaml · compared with origin/main · fetched 2h ago
  3 branches of origin, 1 changing the file

  ● working copy (main @ 025e948)
    origin/feat/rotate-payments  ~ changed           3h ago  Anna  rotate the payments password, add the webhook secret
```

| Key     | In the picker                                                         |
|---------|-----------------------------------------------------------------------|
| `↑`/`↓` | Move between branches                                                 |
| `Enter` | Read the file as that branch has it; on `working copy`, go back to your own file |
| `s`     | Every branch, or only those whose file differs from the base (the default) |
| `f`     | Fetch every branch of the remote (`+refs/heads/*:refs/remotes/origin/*`, `--prune`, no tags, 60 s at most), so new pull requests show up and merged or deleted ones drop out |
| `/`     | Filter by branch name, author or commit subject                       |
| `Esc`   | Clear the filter; then back                                           |

Only the remote-tracking branches of the file's upstream remote are listed (`origin`
when the branch tracks none). A branch without the file says `not on this branch` and
can't be opened. As everywhere else, den never fetches by itself: `f` does.

**The file on a branch.** `Enter` decrypts the branch's version and the base's, and
marks each key against the base: `+` added, `~` changed, `−` removed (with the base's
value, dimmed). A changed key shows both values, the base's, an arrow and the
branch's, masked like any other until `r` or `a`; revealed, the part that differs is
lit up on each side. A value too long for its half of the row is cut to a window
around the change, so one character edited deep in a long token stays in view. `d`
shows only the marked keys. A banner says which version is on screen:

```
  ⎇ viewing origin/feat/rotate-payments @ d2c7d4a, not your working copy
  1 added, 1 changed vs origin/main   b: branch  d: changes only
  5 keys

    db.user                           ••••••••
  ~ db.password                       •••••••• → ••••••••
    api.token                         ••••••••
  + api.webhook_secret                ••••••••
    client.orders.basicauth.clientId  ••••••••
```

With `a`, the changed key reads `~ db.password  battery-staple → tr0ub4dor-3`. `y`
copies the branch's value.

The list's `BRANCH` column marks the secret `⎇ feat/rotate-payments` (or `GIT`, or the
name, when `secrets.columns` leaves `BRANCH` out), and the details box adds a
`Viewing` row with the newest commit on the branch that changed the file. The choice
is per secret and lasts the session: it survives leaving the pane, while the
decrypted values, the branch's and the base's, are dropped as always. A config
reload goes back to the working copy.

**The base** is what the marks and the picker's filter compare with, and the picker
names it. den takes the first of these that your clone has:

1. the upstream of `git.branch`, when it is set;
2. the branch `origin/HEAD` points at;
3. `origin/main`, then `origin/master`;
4. the file's own upstream.

The comparison is with the base as it is now, not where the branch left it: a change
the base made since shows as well.

**While a branch is shown**, `e` and `u` refuse with a message: they act on your
working copy, and `b` → `working copy` goes back to it. `f` fetches every branch and
reads the branch again at its new tip; a branch that is gone (merged or deleted)
falls back to the working copy and says so.

**New keys are asked about.** A sops file's metadata decides where sops sends the
decrypt request, and so where your credentials go: a KMS key in another account, a
role to assume, a Vault address (sops sends your `VAULT_TOKEN` there), an Azure vault.
Anyone who can push a branch can change it. So before decrypting a branch's version,
den compares its keys with the base's, and when the branch names one the base does
not, it asks first:

```
On origin/feat/x, payments dev names keys origin/main does not: Vault key
transit/grab at https://vault.example.com. sops would use your credentials with them
to decrypt it. Decrypt anyway?
```

`n` decrypts nothing. age and PGP keys decrypt on your machine, so a new recipient is
not asked about.

**Nothing touches the disk or the clone.** den reads the ciphertext with `git cat-file`
and hands it to `sops decrypt --filename-override <file> /dev/stdin`, so the plaintext
stays in memory, as for the working copy. Windows has no `/dev/stdin`: there the
ciphertext goes through a private temp file (`0600` in a `0700` folder), removed once
sops is done. Listing branches is offline: one `git for-each-ref` and one
`git cat-file --batch-check` however many branches there are. Fork pull requests
(`refs/pull/*`) and local branches are not listed, and there is no CLI or MCP
equivalent.

## Providers: supported and planned

| Provider | `den.yaml` group | Status | Edit |
|----------|------------------|--------|------|
| SOPS (KMS, age, PGP) | `sops` | Supported | `e` via `sops edit` |
| AWS Secrets Manager | `aws_secretsmanager` | Supported | read-only |
| KeePassXC (`.kdbx`) | `keepassxc` | Supported | read-only |
| HashiCorp Vault (KV v1/v2) | `vault` | Supported | read-only |
| AWS SSM Parameter Store | `aws_ssm` | Planned | — |
| Any CLI (`pass`, `gopass`, `op`, `bw`, …) | `command` | Planned | optional `edit` command |

A planned group in `den.yaml` stops den loading with
`secrets.<group>: unsupported provider`. The commented examples in `den.yaml`
show the config each one is intended to take.

### Planned providers

- **SSM Parameter Store (`aws_ssm:`)** would read through the AWS SDK like Secrets
  Manager: one `parameter`, or every parameter under a `path` (optionally
  `recursive`). SecureString values would be decrypted, which needs `kms:Decrypt`.
  The status checks would be the same as for Secrets Manager.
- **Any command (`command:`)** would run a `get` command that prints the secret,
  either as JSON (flattened like SOPS) or as `key: value` lines, with `requires:`
  naming the binary the status should check for. An optional `edit` command would
  enable `e`. This covers `pass` / `gopass`, the 1Password CLI (`op`) and the
  Bitwarden CLI (`bw`, which needs `BW_SESSION`) without code changes in den.

### Candidates, not designed yet

- Azure Key Vault (`az keyvault secret show`)
- Google Secret Manager (`gcloud secrets versions access`)
- Kubernetes Secrets (`kubectl get secret`, values base64-decoded)
- Native 1Password or Bitwarden providers, if the `command` group turns out to be
  too limited for them

### Other planned improvements

- **KeePassXC:** YubiKey challenge-response databases, and the git status of a
  `.kdbx` kept in a repository, as SOPS files have.
- **Vault:** editing (`vault kv patch`), and other secrets engines than KV
  (for example dynamic database credentials).
- **Using secrets elsewhere:** an [RDS service](../rds/README.md#a-password-from-a-secret)
  can log in with a username and password from a secret. Other data stores and runbook
  parameters are planned.

### Adding a provider

A provider is a package under `internal/secrets/<name>/`:
- **Required:** an `Item` implementing `secrets.Item`: name, location, details,
  a status check that never decrypts, and `Read`.
- **Optional:** `Editor` (the `e` key), `Unlocker` (a password den must ask for),
  `Locker`, `Browser` (pick entries from a list), `Toggler` (extra dots in the
  details box), `Viewer` (values that nest, opened as a tree unless `view:
  flat`) and `AWSUser` (read through an AWS profile, so the status is checked
  again after an SSO login). The pane finds these at runtime, so it needs no
  change for a new provider.
- **Config:** a spec in `internal/config/schema.go`, with validation in
  `validateSecrets`, and a loop in `Items` in
  `internal/secrets/providers/providers.go`, which also fills an empty `view`
  from `secrets.view`.
- **Shared helpers in `internal/secrets`:** `AWSLogins.Check` for the AWS profile
  and SSO checks, and `FlattenJSON` for JSON secrets, which keeps each value's
  path for the tree view. `Items` hands every AWS-backed item the same
  `AWSLogins`, so the AWS config is read once however many secrets use it. Such
  a provider takes it in its constructor and implements `AWSUser`.
