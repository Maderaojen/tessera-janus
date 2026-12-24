# ADR-003: Isolate Antigravity CLI (`agy`) via `HOME` while preserving host tool config

## Status

Accepted

Two notes from 2026-12:

- The adapter is `providers/agy.json` since ADR-004; the names of shell functions below
  are those of the earlier version. Skills come from the `skills` folder of the settings.
- That several accounts work is not confirmed. `agy` may keep its login in the keyring of
  the system, which `HOME` does not separate. The README says so.

## Context

`claude`, `codex`, and `copilot` expose dedicated state-directory environment variables (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `COPILOT_HOME`). By contrast, Antigravity CLI (`agy`) ignores `AGY_HOME`, `ANTIGRAVITY_HOME`, `ANTIGRAVITY_CLI_HOME`, `ANTIGRAVITY_CONFIG_DIR`, `GEMINI_HOME`, `GEMINI_CLI_HOME`, `XDG_CONFIG_HOME`, and `XDG_DATA_HOME` for its state directory, and resolves `$HOME/.gemini/antigravity-cli/` solely from `HOME`.

Testing `env HOME="$tmp" agy conversations list` and `env HOME="$tmp" agy usage` confirmed that overriding `HOME` cleanly isolates authentication state, settings, and conversations from the user's native `~/.gemini/antigravity-cli/`. Meanwhile, `bwrap` bind-mounting fails on environments that restrict unprivileged user namespaces (`Permission denied`), so it cannot serve as the default adapter strategy.

## Decision

`providers/agy/provider.sh` isolates each profile by setting `HOME` to the Janus profile directory during `provider_launch`:

- `provider_native_home` reports `$HOME/.gemini/antigravity-cli`.
- `provider_skill_dir` reports `<profile>/.gemini/config/skills` so `link_mnemosyne_skill` places skills where `agy` discovers global skills.
- `provider_conversation_root` maps native `~/.gemini/antigravity-cli` to `.../conversations`, and Janus profile homes to `<profile>/.gemini/antigravity-cli/conversations`.
- Before switching `HOME`, `provider_launch` preserves `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME` (falling back to the real `$HOME` paths if unset) and sets `GIT_CONFIG_GLOBAL` to `$real_home/.gitconfig` when unset and present.

## Consequences

- Native `agy` and `~/.gemini/antigravity-cli` remain completely untouched.
- XDG-compliant tools and global Git config continue working inside `agy` sessions.
- Tools launched inside `agy` that read `$HOME` directly without XDG or dedicated env vars (such as `~/.ssh` when not using `ssh-agent`, or `~/` expansion) will resolve against the profile directory rather than the real home directory.
