# ADR-001: Preserve native CLIs and isolate Janus profiles

## Status

Accepted

## Context

Users may already have `claude` or `codex` installed, authenticated, and in daily use.
Janus must add multi-account support without shadowing native commands or changing their
existing configuration. Claude and Codex expose different environment variables, but both
can be launched with an alternate state directory.

## Decision

Janus will install one management command, `janus`, and generate only explicitly named wrapper
commands. It will never create or replace `claude` or `codex`.

Each Janus profile owns an isolated directory under `~/.config/madera/janus/profiles/<profile-id>` by
default. The selected provider adapter maps that directory to the provider-specific
environment variable:

- Claude: `CLAUDE_CONFIG_DIR`
- Codex: `CODEX_HOME`

The shared core owns profile metadata, validation, command generation, and lifecycle commands.
Provider adapters own executable discovery and provider-specific environment setup.

## Alternatives considered

### Replace the native command

Rejected because it can cause recursive wrappers, silently change existing behavior, and make
Janus failures affect the user's normal CLI workflow.

### One monolithic provider-aware script

Rejected because provider-specific behavior will likely diverge as more CLIs are supported.
The common core remains shared while adapters provide a stable extension boundary.

### Share the native state directory

Rejected because it mixes credentials, settings, extensions, and local conversation history.

## Consequences

Janus profiles require a separate login even when they use the same upstream account. Local
conversation history is intentionally split between the native profile and Janus profile; Janus
will document this and will not attempt unsafe automatic history migration.

The generated command name is user-controlled, but it must not collide with an existing
command or another Janus profile.
