# Contributing

- `scripts/check.sh` runs what a pull request has to pass. It needs Go 1.22 or newer,
  bash and git. Tests use a home folder and AI tools of their own, never your profiles.
- `scripts/install-from-source.sh` builds Janus from your copy and installs it.
- Every text a person reads is in `locales/`, in English and Traditional Chinese as used
  in Taiwan, with the same keys. The two READMEs say the same too. If you do not write
  one of the languages, say so in the pull request.
- One word for one thing:

  | English | 中文 | |
  | --- | --- | --- |
  | profile | 帳號設定 | one account of one tool, with its folder and command |
  | tool | 工具 | Claude Code, Codex…; `provider` in the code, the JSON and the files |
  | command | 指令 | what starts a profile; `wrapper` in the code |
  | usual account | 原本的帳號 | what the tool uses without Janus; `native` in the JSON |
  | panel | 控制面板 | what `janus-cli` opens |

- Other programs read `janus manage` (protocol 1), `janus list --json`,
  `janus paths` and the exit codes. They stay compatible and are not translated.
- What Janus does and why: [SPEC.md](SPEC.md) and [docs/decisions](docs/decisions). For a
  larger change, open an issue first. Janus uses no Go modules but the standard library.
- Everything here is public, also the address you commit with. If yours should stay
  private, use the
  [noreply address](https://docs.github.com/en/account-and-profile/setting-up-and-managing-your-personal-account-on-github/managing-email-preferences/setting-your-commit-email-address)
  GitHub gives you. In files, use `~`, `/home/me` and made-up addresses: the check stops
  real ones.
- A new version is a new `internal/version/version.go` and a part of `CHANGELOG.md`,
  written for users. The release takes its notes from there.
