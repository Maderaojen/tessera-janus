# ADR-004: Zero-dependency Go single binary and declarative provider registry

## Status

Accepted

## Context

Janus previously combined Bash core scripts, a Python interactive TUI (`janus-cli`), and a Python management protocol layer (`manage.py`, `install.py`, last in 0.2.0). That split introduced three structural problems:

1. **Cross-platform friction**: macOS ships Bash 3.2 (lacking `mapfile` and GNU `readlink -f`/`realpath -m`), while Windows has neither Bash nor `fcntl.flock`.
2. **Runtime dependency**: Requiring Python 3 prevented Janus from being a self-contained CLI tool.
3. **Dynamic shell sourcing**: `providers/<name>/provider.sh` executed arbitrary shell code when loaded, creating a security and portability boundary.

## Decision

Rewrite Janus as a **zero-dependency Go (`1.22+`) single static binary** (`cmd/janus`):

- **Single binary, dual entrypoints**: `janus` serves CLI subcommands (`add`, `import`, `remove`, `list`, `paths`, `run`, `doctor`, `manage`, `install`, `ui`), and invoking it as `janus-cli` (via symlink or copy) launches the interactive control panel.
- **Declarative provider specs**: Built-in providers (`claude`, `codex`, `copilot`, `agy`) are embedded JSON descriptors (`providers/*.json`) with optional external JSON overrides under `$JANUS_ROOT/providers/` or `$JANUS_CONFIG_DIR/providers/`, eliminating arbitrary shell script execution.
- **Hestia compatibility**: Implements `janus manage capabilities | list | create | remove` (protocol v1) with file locking (`flock` on Unix, `LockFileEx` on Windows), atomic writes, rollback on failure, `labels.json`, and pre-created `conversation_root` directories.
- **Safe `remove`**: Removes registry entries and verified Janus wrappers by default while preserving data; `--purge` deletes only directories strictly inside `$JANUS_PROFILE_ROOT`.

## Consequences

- Zero runtime dependencies (no Python, no Bash 4+, no external Go modules).
- One Linux host can cross-compile release binaries for `linux/amd64`, `darwin/arm64`, `darwin/amd64`, and `windows/amd64` in seconds.
- Any new provider requires only a declarative `.json` descriptor rather than OS-specific shell scripts.
