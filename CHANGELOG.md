# Changelog

## 0.5.0

The first public version.

- Use several accounts of Claude Code, Codex or Copilot CLI at the same time, and perhaps
  of Antigravity CLI (see below). Each profile has its own command, login, settings and conversations; the account
  you already use stays as it is.
- `janus add` makes a profile, `janus import` uses a folder you already have without
  moving it, and `janus-cli` does it all in a panel.
- `janus remove` keeps the data of a profile unless you ask to delete it.
  `janus uninstall` never deletes it.
- `janus doctor` finds missing tools and commands, and variables that make every profile
  use the same account.
- Skills you put in one folder are in every new or imported profile.
- English and Traditional Chinese.
- For Linux, macOS and Windows, on 64-bit Intel, AMD and ARM processors.

Good to know:

- Only Claude Code has been tried in practice, and only on Linux. For Antigravity CLI it is not confirmed
  that several accounts work: it may keep its login outside the profile.
- Janus is unofficial, and for accounts you are entitled to use yourself.
