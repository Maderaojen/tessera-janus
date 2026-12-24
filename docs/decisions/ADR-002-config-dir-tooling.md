# ADR-002: Surface the profile config directory instead of redirecting native tooling

## Status

Accepted

## Context

Janus profiles run each provider with an isolated state directory
(`CLAUDE_CONFIG_DIR` / `CODEX_HOME`, see ADR-001). Many external tools, shell
snippets, and AI agents assume the provider's default directory — `~/.claude` or
`~/.codex`. The Claude Code `statusline-setup` agent, for example, writes to
`~/.claude/settings.json` unconditionally.

Under a Janus command these edits land in a file the provider never reads. There is
no error; the change simply has no effect, which is expensive to debug.

This is not a Janus defect — it is the direct consequence of isolation — but it is a
predictable way Janus users get surprised.

## Decision

Janus will make the real location obvious and let the user act on it:

- `janus add` prints the profile's config directory and a note that tools assuming
  the provider default will not affect the profile.
- `janus list` shows each profile's config directory.
- Provider adapters expose `provider_native_home` so the note can name the exact
  default path the profile bypasses.
- The README documents which file to edit per provider.

Janus will not modify, copy, or watch these files on the user's behalf, and it will
not prompt to "fix" a profile that is already set up. Isolation and the "ask
first" boundary from ADR-001 both argue against touching user configuration
implicitly.

## Alternatives considered

### Redirect or symlink `~/.claude` into the active profile

Rejected. It reintroduces exactly the shared-state coupling ADR-001 rejected, and
breaks the native CLI whenever a Janus command last set the link.

### Copy `~/.claude/settings.json` into new profiles at `janus add`

Rejected as an implicit import of user configuration. Could be offered later as an
explicit opt-in flag, not a default.

## Consequences

Users must edit `~/.config/madera/janus/profiles/<name>/settings.json` (or `config.toml`)
directly, and re-run any provider-specific setup tool with the profile directory
as its target. `janus` output and the README now point at that path.
