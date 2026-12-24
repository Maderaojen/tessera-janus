# Tessera Janus

English | [繁體中文](README.zh-TW.md)

Janus (the command `janus`) lets you use several accounts of Claude Code, Codex or
Copilot CLI on one computer, side by side. Each account gets a command of its own, so
`work` opens your work account while `claude` stays what it was. Antigravity CLI is there
too, but [not confirmed](#what-has-been-tried).

```text
$ janus list
PROFILE   TOOL    COMMAND   STATE  FOLDER
work      claude  work      ready  ~/.config/madera/janus/profiles/work
personal  claude  personal  ready  ~/.config/madera/janus/profiles/personal
client    codex   client    ready  ~/.config/madera/janus/profiles/client

Without Janus, these commands use your usual accounts:
COMMAND  FOLDER
claude   ~/.claude
codex    ~/.codex
```

- **At the same time.** Run `work` in one terminal and `personal` in the next. No
  logging out and in again.
- **Kept apart.** A *profile* is one account of one tool. It has its own login,
  settings, extensions and conversations, in its own folder.
- **Your usual account is not touched.** `claude`, `codex`, `copilot` and `agy` keep
  working as before, with the login they have.
- **Nothing in between.** Janus starts the tool with another settings folder and
  steps aside. It does not read your logins and sends nothing anywhere.

Janus is for accounts you are entitled to use yourself, such as one from work and one
of your own. It is not for sharing accounts or for getting around the limits of a
plan; the terms of each tool apply to every account.

It is an unofficial project, not connected with Anthropic, OpenAI, GitHub or Google.

## Install

Linux and macOS:

```sh
curl -fsSL https://github.com/Maderaojen/tessera-janus/releases/latest/download/install.sh | sh
```

Windows, in PowerShell:

```powershell
irm https://github.com/Maderaojen/tessera-janus/releases/latest/download/install.ps1 | iex
```

This installs Janus for your user only, without `sudo`, after checking it against the
checksums of the release. The program goes in `~/.local/share/janus` and its commands in
`~/.local/bin`. When that second folder is not on your PATH, the installer says which line
to add; on Windows it adds the folder itself.

**Update:** run the same line again. Your profiles stay.

**Uninstall:** `janus uninstall` removes the program and the commands Janus made. It
never deletes the data of your profiles, and says where it is.

## Add an account

```sh
janus add
```

Janus asks for the tool, a name and a command, and makes the profile. Start it with the
command and log in once, as you usually do:

```sh
work
```

What you write after the command goes to the tool: `work --help` shows the help of
Claude Code. If the tool is not installed yet, Janus offers to run the installer of
Claude Code or Codex on Linux and macOS, and shows its address first.

`janus ui`, or `janus-cli` for short, opens a panel to start, add, check and remove profiles with the keyboard.

### Use a folder you already have

If you already keep a second account in a folder of its own, for example with
`CLAUDE_CONFIG_DIR`, make it a profile. Nothing is moved or copied:

```sh
janus import claude work ~/.claude-work
```

## Remove an account

```sh
janus remove work            # the profile and its command; the data stays
janus remove --purge work    # also deletes its folder, after asking
```

After `janus remove`, Janus shows how to use the data again. `--purge` cannot be undone. It
only deletes folders Janus made itself, never one you imported. A login that the tool
keeps outside that folder, such as in the Keychain of macOS, is not deleted.

## When every profile is the same account

Some environment variables contain a login, and the tools use them before the login of the
profile. While one is set, every profile of that tool may use the same account:

| Tool | Variables |
| --- | --- |
| Claude Code | `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN` |
| Codex | `CODEX_ACCESS_TOKEN`, `CODEX_API_KEY` (only in uses such as `codex exec`) |
| Copilot CLI | `COPILOT_GITHUB_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` |
| Antigravity CLI | `AGY_ADC_AUTH` |

`janus doctor` names the ones that are set, never their values. Janus does not remove
them, because you may have set them on purpose. To do so yourself: `unset NAME`, and
delete the line from the startup file of your shell.

## What has been tried

| Tool | |
| --- | --- |
| Claude Code (`claude`) | in use with several accounts on Linux; not yet on macOS and Windows, where only Janus itself was tested |
| Codex (`codex`), Copilot CLI (`copilot`) | set up as their documentation says, not tried in practice yet |
| Antigravity CLI (`agy`) | several accounts are not confirmed: it may keep its login in the keyring of your system, outside the profile |

If you try one of them, please [say how it went](https://github.com/Maderaojen/tessera-janus/issues).

## Settings of a profile

Each profile reads its own settings, not those in `~/.claude` or `~/.codex`. Change them
in its folder, which `janus list` shows: `settings.json` for Claude Code, `config.toml`
for Codex.

Everything Janus keeps is in `~/.config/madera/janus`, on Windows in
`%APPDATA%\madera\janus` (`madera` is the folder all Tessera tools share):

- `profiles/` has a folder for each profile. It holds logins: do not share it.
- `skills/` is yours to make, for skills: instructions an AI tool can load. Every folder
  you put in it is linked into the skills of each new or imported profile, so that all of
  them have the same ones.
- `providers/` is yours to make too. A JSON file in it teaches Janus another tool; the
  [built-in ones](providers) show how.

Janus speaks English and Traditional Chinese and follows your system's language.
`JANUS_LANG=en` or `JANUS_LANG=zh-TW` chooses one.

`janus --help` lists every command. For scripts there are `janus list --json` and
`janus paths --json`.

## Other tools by the same maker

- [Tessera Hestia](https://github.com/Maderaojen/tessera-hestia): use the AI tools in
  your computer's terminal from your phone.
- [Foruli](https://github.com/Maderaojen/foruli): groups the folders in your terminal
  without moving them.
- [specula](https://github.com/Maderaojen/specula): looks at files in the terminal:
  text, pictures, PDF, Office documents, archives.
- [instrumenta](https://github.com/Maderaojen/instrumenta): looks after USB drives on
  Linux: mount, check, back up, format, and make one that installs an operating system.

Hestia finds your Janus profiles by itself. When Foruli groups with AI, you can choose
one. Janus works without either of them.

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) says how to build and check Janus,
[SECURITY.md](SECURITY.md) how to report a security problem.

## License

MIT, see [LICENSE](LICENSE).
