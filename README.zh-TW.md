# Tessera Janus

[English](README.md) | 繁體中文

Janus（指令是 `janus`）讓你在同一台電腦上，同時使用多個 Claude Code、Codex 或 Copilot CLI 帳號。每個帳號有自己的指令：
`work` 開啟工作帳號，`claude` 仍是你原本的帳號。也可以選 Antigravity CLI，但[尚未確認](#哪些已經試過)。

```text
$ janus list
帳號設定  工具    指令      狀態      資料夾
work      claude  work      可以使用  ~/.config/madera/janus/profiles/work
personal  claude  personal  可以使用  ~/.config/madera/janus/profiles/personal
client    codex   client    可以使用  ~/.config/madera/janus/profiles/client

不透過 Janus 時，這些指令使用你原本的帳號：
指令    資料夾
claude  ~/.claude
codex   ~/.codex
```

- **同時使用。** 在一個終端機執行 `work`，在另一個執行 `personal`，不用一直登出再登入。
- **各自分開。** 一個「帳號設定」就是一個工具的一個帳號，登入、設定、擴充功能和對話紀錄
  都放在自己的資料夾。
- **不動你原本的帳號。** `claude`、`codex`、`copilot` 和 `agy` 照常使用，登入狀態不變。
- **不介入使用過程。** Janus 只是換一個設定資料夾來啟動工具，不會讀取你的登入資料，
  也不會傳送任何資料。

Janus 是給你本來就有權使用的帳號用的，例如公司的帳號和自己的帳號。它不是用來共用帳號，
也不是用來避開方案的用量限制；每個帳號都要遵守該工具的使用條款。

這是非官方的專案，和 Anthropic、OpenAI、GitHub、Google 都沒有關係。

## 安裝

Linux 和 macOS：

```sh
curl -fsSL https://github.com/Maderaojen/tessera-janus/releases/latest/download/install.sh | sh
```

Windows，在 PowerShell 裡執行：

```powershell
irm https://github.com/Maderaojen/tessera-janus/releases/latest/download/install.ps1 | iex
```

只會為你這個使用者安裝，不需要 `sudo`，安裝前會核對發布版本的檢查碼。程式放在
`~/.local/share/janus`，指令放在 `~/.local/bin`。如果放指令的資料夾不在 PATH 裡，安裝程式會告訴你
要加哪一行；在 Windows 上會自動加入。

**更新：** 再執行一次同一行指令，帳號設定都會保留。

**移除：** `janus uninstall` 會移除程式和 Janus 建立的指令，但不會刪除帳號設定的資料，
並會告訴你資料在哪裡。

## 新增帳號

```sh
janus add
```

Janus 會詢問工具、名稱和指令，然後建立帳號設定。接著用這個指令啟動，照平常的方式登入一次：

```sh
work
```

指令後面的內容會交給工具，例如 `work --help` 顯示的是 Claude Code 的說明。如果還沒安裝工具，
在 Linux 和 macOS 上，Janus 可以替你執行 Claude Code 或 Codex 的安裝程式，執行前會先顯示網址。

`janus ui`（或 `janus-cli`）會開啟控制面板，用鍵盤就能啟動、新增、檢查和移除帳號設定。

### 使用現有的資料夾

如果你已經把第二個帳號放在另一個資料夾，例如用 `CLAUDE_CONFIG_DIR`，可以直接納入成為帳號設定，
不會搬動或複製檔案：

```sh
janus import claude work ~/.claude-work
```

## 移除帳號

```sh
janus remove work            # 移除帳號設定和指令，保留資料
janus remove --purge work    # 詢問後，連資料夾一起刪除
```

執行 `janus remove` 後，Janus 會告訴你怎麼再使用這些資料。加上 `--purge` 則無法復原，而且只會刪除 Janus 自己
建立的資料夾，不會刪除你納入的資料夾。工具放在資料夾以外的登入（例如 macOS 的鑰匙圈）不會刪除。

## 所有帳號設定都用到同一個帳號時

有些環境變數本身就是一組登入，工具會先用它，不用帳號設定裡的登入。只要設了其中一個，
同一個工具的所有帳號設定就可能都用同一個帳號：

| 工具 | 環境變數 |
| --- | --- |
| Claude Code | `ANTHROPIC_API_KEY`、`ANTHROPIC_AUTH_TOKEN`、`CLAUDE_CODE_OAUTH_TOKEN` |
| Codex | `CODEX_ACCESS_TOKEN`、`CODEX_API_KEY`（只影響 `codex exec` 這類用法） |
| Copilot CLI | `COPILOT_GITHUB_TOKEN`、`GH_TOKEN`、`GITHUB_TOKEN` |
| Antigravity CLI | `AGY_ADC_AUTH` |

`janus doctor` 會列出目前設了哪些，只顯示名稱，不顯示內容。這可能是你刻意設定的，所以 Janus
不會移除。要自己移除，請執行 `unset 變數名稱`，並從 shell 的啟動檔刪除那一行。

## 哪些已經試過

| 工具 | |
| --- | --- |
| Claude Code（`claude`） | 在 Linux 上已實際用於多個帳號；在 macOS 和 Windows 上只測試過 Janus 本身，還沒有搭配它使用 |
| Codex（`codex`）、Copilot CLI（`copilot`） | 依官方文件設定，還沒有實際試過 |
| Antigravity CLI（`agy`） | 還不確定能不能使用多個帳號：它可能把登入存在系統的鑰匙圈，不在帳號設定裡 |

如果你試了其中一個，歡迎[告訴我們結果](https://github.com/Maderaojen/tessera-janus/issues)。

## 調整帳號設定的內容

每個帳號設定只讀自己的設定，不會讀 `~/.claude` 或 `~/.codex` 裡的。要調整時，請改它資料夾裡的
檔案（`janus list` 會顯示位置）：Claude Code 是 `settings.json`，Codex 是 `config.toml`。

Janus 的所有資料都在 `~/.config/madera/janus`，Windows 上是 `%APPDATA%\madera\janus`
（`madera` 是 Tessera 系列工具共用的資料夾）：

- `profiles/`：每個帳號設定一個資料夾，裡面有登入資料，請不要分享給別人。
- `skills/`：可以自己建立，用來放 skill（AI 工具可以載入的指示）。裡面的每個資料夾，都會連結到
  之後新增或納入的帳號設定，讓它們有相同的 skill。
- `providers/`：也可以自己建立。放一個 JSON 檔，Janus 就能支援另一個工具，寫法請參考
  [內建的檔案](providers)。

Janus 有英文和繁體中文，會依照系統的語言顯示，也可以用 `JANUS_LANG=en` 或 `JANUS_LANG=zh-TW` 指定。

`janus --help` 列出所有指令。寫腳本時可以用 `janus list --json` 和 `janus paths --json`。

## 同一位作者的其他工具

- [Tessera Hestia](https://github.com/Maderaojen/tessera-hestia)：用手機操作電腦終端機裡的 AI 工具。
- [Foruli](https://github.com/Maderaojen/foruli)：將終端機裡的資料夾分組，不會搬動它們。
- [specula](https://github.com/Maderaojen/specula)：在終端機裡看檔案，包括文字、圖片、
  PDF、Office 文件和壓縮檔。
- [instrumenta](https://github.com/Maderaojen/instrumenta)：在 Linux 上管理 USB 隨身碟，
  可以掛載、檢查、備份、格式化，以及製作系統安裝碟。

Hestia 會自動找到 Janus 的帳號設定；Foruli 用 AI 分組時，也可以選擇其中一個。
不裝它們，Janus 也能使用。

## 參與開發

怎麼建置和檢查 Janus，請看 [CONTRIBUTING.md](CONTRIBUTING.md)；回報安全性問題，請看
[SECURITY.md](SECURITY.md)。

## 授權

MIT，請看 [LICENSE](LICENSE)。
