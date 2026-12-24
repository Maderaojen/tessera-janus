# ADR-005: The maintainer's computers get Janus from their deployment tool

## Status

Accepted (2026-12-23). Nothing here matters for using Janus: people install a release as
the README says. It explains `platform.json` and `scripts/rollout/`, and why
`janus install` leaves links to elsewhere alone.

## Context

Each of the maintainer's computers built Janus from whatever checkout it had, so each ended
up with a different build in `~/.local/share/janus/versions/<version>-<sha256 of the binary>`.
Their deployment tool, `rollout`, puts registered projects on the computers that want them,
keeps them on the newest healthy commit of `main`, and can go back.

Hestia and the commands Janus writes for profiles only need the path of the program: Hestia
looks up `janus` on `PATH`, then `~/.local/bin/janus`; every such command runs
`~/.local/bin/janus run <name>`.

## Decision

- `platform.json` (`platform-project/1`) is the contract with that tool: how to build
  `janus`, its commands `janus` and `janus-cli`, and the checks of a pull request. rollout
  links `~/.local/bin/janus` and `~/.local/bin/janus-cli` to
  `~/.local/opt/tessera-janus/current/janus/.release/janus/bin/janus`, so the path stays
  the same.
- Any of the computers may build for all, so `scripts/rollout/build.sh` cross-compiles
  `linux/amd64`, `linux/arm64`, `darwin/arm64` and `darwin/amd64` into `libexec/`, and
  `bin/janus` (`scripts/rollout/janus`) picks the right one and runs it under the
  name it was called by (`exec -a "$0"`), so `janus-cli` still opens the panel.
- `janus install`, `janus uninstall` and the install scripts are for everyone else. They
  refuse to touch a link that leads elsewhere, so the two never fight over
  `~/.local/bin/janus`.

Rejected: a build per computer (the tool picks the builder, not the computer that asks);
running `janus install` from a publish step (no health check or way back, and two
stores of versions); a wrapper with an environment (a Python start per call,
and the name `janus-cli` is lost).

## Consequences

- One release is about 4 × 2.5 MB. `janus --version` is the health check, so a release
  whose program does not start is taken back.
- `~/.local/share/janus/versions/` is no longer updated there, but stays for going back.
- rollout does not take over the links of `janus install`. When a computer changes over,
  place the project with `--prepare`, run `scripts/rollout/handover take`, which records
  and moves the two links away, then place it for good. `scripts/rollout/handover back`
  returns to the earlier install.
