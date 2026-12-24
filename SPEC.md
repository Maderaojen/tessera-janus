# Spec: Janus

## Objective

Provide isolated, named profiles for multiple AI command-line tools as a zero-dependency cross-platform Go binary (Linux, macOS, Windows), leaving each provider's native command and existing configuration untouched.

## Commands

```text
janus add                                          Create a profile interactively
janus import PROVIDER PROFILE PATH [COMMAND]       Register an existing directory in place
janus remove [--purge] [--yes] [PROFILE]           Unregister profile & wrapper (keep data by default)
janus list [--json]                                List Janus and native profiles
janus paths [--json]                               Output profile and conversation roots
janus run [NAME] [args...]                         Run a profile directly or pick from menu
janus doctor                                       Check provider executables and registered profiles
janus ui | janus-cli                               Interactive control panel
janus install [--data-dir D] [--bin-dir B]         Versioned self-installation, brings back missing profile commands
janus uninstall [--yes] [--data-dir D] [--bin-dir B]  Remove the program and the commands Janus wrote, never the data
janus manage capabilities|list|create|remove       Machine-readable JSON management protocol (v1)
```

## Project structure

```text
cmd/janus/              CLI entrypoint (janus & janus-cli)
providers/              Embedded declarative provider JSON descriptors
internal/
  version/              Binary & manage protocol version constants
  validation/           Input & path validation
  provider/             Declarative provider registry & launch env builder
  problem/              Errors as a fixed key and details
  text/                 Texts in the language of the person, from locales/
  config/               Config paths, profiles.tsv & labels.json atomic store
  platform/             OS-specific lock, exec, wrapper, symlink & terminal helpers
  profile/              Core profile lifecycle, manage protocol & installer
  ui/                   Interactive dashboard
locales/                Every text a person reads, one JSON file per language
install.sh, install.ps1 Installers that download a release and run `janus install`
scripts/                Checks, release build, install from source, rollout (ADR-005)
docs/decisions/         Architecture decisions
```

## Storage model

Janus metadata is stored under `${MADERA_HOME:-${XDG_CONFIG_HOME:-$HOME/.config}/madera}/janus`.
Profile state defaults to `.../madera/janus/profiles/<profile-id>`. Credentials remain owned by the
provider CLI and are never copied by Janus. On Windows the base is `%APPDATA%\madera`.

Folders in `.../madera/janus/skills` are linked into each new or imported profile. The skill
`~/.agents/skills/mnemosyne` (or `JANUS_MNEMOSYNE_SKILL_DIR`) is linked too when it is there:
Janus did so before the folder existed.

## What stays the same

Other programs rely on `janus manage` (protocol 1), `list --json`, `paths` with and without
`--json`, the exit codes and the error codes. They are not translated. Texts for people may
change in any version.

## Boundaries

- Always: preserve native provider commands (`claude`, `codex`, `copilot`, `agy`); validate names and paths; use isolated profiles; lock and atomically write registry updates.
- Ask first: deleting a profile directory (`--purge` required, restricted to Janus-managed directories under `profiles/`).
- Never: overwrite native or non-Janus commands, commit credentials, execute arbitrary shell provider scripts, or merge provider history implicitly.

## Success criteria

- Single zero-dependency Go binary compiles cleanly for Linux, macOS, and Windows.
- `janus` creates, imports, lists, runs, doctors, and removes profiles for any registered provider.
- `janus manage` satisfies Hestia protocol v1 (`capabilities`, `list`, `create`, `remove`).
- `agy` profiles isolate `HOME` (and `USERPROFILE` on Windows) while preserving `XDG_*` and `GIT_CONFIG_GLOBAL`.
- `scripts/check.sh` passes.
