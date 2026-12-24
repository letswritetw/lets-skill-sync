<p align="center"><img src="docs/logo.png" alt="Let's Skills Sync" width="480"></p>

# Let's Skills Sync（`lss`）

GitHub 專案名稱：`letswritetw/lets-skill-sync`。

把 AI agent 的 **skills** 安裝一次，就透過 **GitHub** 同步到你所有裝置（macOS、Windows、Linux）上的所有 agent（Claude Code、Codex、Gemini CLI、Copilot CLI、Cursor、OpenCode、Windsurf…）。

- 單一 Go 執行檔，不需要 Node / Python 執行環境
- 你的 skills 存在**你自己的 GitHub repo**（建議 private），換電腦 `lss init --repo` 一行就回來
- 每台裝置各自決定要給哪些 agent、要不要排除某些 skill
- macOS/Linux 用 symlink；Windows 用 **directory junction**（不需要管理員、不需要開發人員模式），失敗會自動改成複製

> 第一階段：skills。第二階段：MCP 設定同步（見 [docs/ROADMAP.md](docs/ROADMAP.md)）。

## 運作方式

```
        GitHub（你的 private repo = hub）
         ▲ push            │ pull
         │                 ▼
  ┌──────────────┐   ┌──────────────┐
  │ Mac mini     │   │ 公司 Win 11   │   ...每台裝置都有一份 ~/.lss/hub
  │ ~/.lss/hub   │   │ ~/.lss/hub   │
  └──────┬───────┘   └──────┬───────┘
         │ sync             │ sync
   ~/.claude/skills    ~/.claude/skills (junction)
   ~/.agents/skills    ~/.copilot/skills
```

hub repo 的結構：

```
hub/
  lss.yaml               hub 格式版本
  skills/<name>/SKILL.md skill 本體（唯一真實來源）
  sources/<name>.yaml    這個 skill 從哪裡裝的（repo、路徑、ref、commit）
  devices/<id>.yaml      每台裝置的設定：OS、啟用哪些 agent、排除哪些 skill
  .gitattributes         統一換行為 LF，避免 Windows/macOS 來回改檔
```

**每個 skill、每台裝置各一個檔案**，所以兩台電腦同時安裝不同 skill、或各自改自己的設定，push 時不會發生 git 衝突。真的改到同一個檔案時，`lss` 會中止 rebase、保留你本機的修改，並告訴你怎麼處理，不會弄壞 hub。

## 安裝

### 方法一：安裝精靈（推薦）

到 [Releases 最新版](https://github.com/letswritetw/lets-skill-sync/releases/latest) 下載，雙擊後照畫面按「繼續／下一步」：

| 系統 | 下載 | 裝好之後 |
|---|---|---|
| macOS（M 系列和 Intel 都適用） | `lss-macos.pkg` | 「應用程式」裡會有 **Let's Skills Sync**，點它就打開介面；終端機也能直接打 `lss` |
| Windows 11 | `lss-windows-x64.msi`（ARM 電腦用 `lss-windows-arm64.msi`） | 「開始」選單會有 **Let's Skills Sync**；精靈最後一頁勾選「Open Let's Skills Sync now」會直接打開 |

Windows 版裝在你自己的帳號底下，不需要系統管理員權限。Mac 版會要你輸入一次電腦密碼，因為要放到 `/usr/local/bin`。

Mac 版（v0.3.8 起）有 Apple Developer ID 簽章並通過 Apple 公證，雙擊就能安裝，不會出現「無法驗證開發者」。

Windows 版還沒有簽章，第一次打開出現「Windows 已保護您的電腦」時，按「其他資訊」→「仍要執行」。

移除：Windows 到「設定 → 應用程式」移除 Let's Skills Sync；macOS 在終端機執行
`sudo rm /usr/local/bin/lss && sudo rm -rf "/Applications/Let's Skills Sync.app" && sudo pkgutil --forget tw.letswrite.lss`。

Windows 不想用安裝精靈的話，同一頁也有 `install-lss-windows.cmd`，雙擊就會跑下面的一行指令。Mac 請用 `lss-macos.pkg`。

### 方法二：貼一行指令

**macOS / Linux**（終端機貼上一行）：

```bash
curl -fsSL https://raw.githubusercontent.com/letswritetw/lets-skill-sync/main/install.sh | sh
```

**Windows 11**（PowerShell 貼上一行）：

```powershell
irm https://raw.githubusercontent.com/letswritetw/lets-skill-sync/main/install.ps1 | iex
```

安裝程式會自動判斷系統與 CPU（Mac M 系列 = arm64），下載對應的執行檔，驗證 SHA-256 檢查碼，放到 `~/.local/bin`（Windows：`%LOCALAPPDATA%\Programs\lss`），並把它加進 PATH。不需要 Go、Node 或系統管理員權限。

> **私有 repo 注意**：上面兩行只在這個 repo 公開時能直接用。repo 是 private 的話，先安裝 [GitHub CLI](https://cli.github.com/) 並執行 `gh auth login`，安裝程式下載失敗時會自動改用 `gh` 下載 release。

### 更新 lss 本身

```bash
lss self-update          # 下載最新版、驗證 SHA-256 後換掉目前的 lss
lss self-update --check  # 只看有沒有新版
```

介面打開時也會檢查，有新版會在最上方出現「lss vX 推出了」，按「更新」即可。更新只換掉 lss 程式，hub、skills 和設定都不受影響；換完要重新開一次 lss 才會用新版。用 .pkg 安裝在 macOS 的（`/usr/local/bin` 需要管理員權限），會改成下載新版安裝精靈並幫你打開。重新執行安裝精靈或安裝指令同樣可以升級。

lss 需要 git：macOS 執行 `xcode-select --install`；Windows 執行 `winget install --id Git.Git -e`。GitHub 登入沿用 git 的設定（`gh auth login && gh auth setup-git`、Git Credential Manager 或 macOS 鑰匙圈），lss 本身不存任何 token。

## 操作介面

```bash
lss          # 不加參數就會在瀏覽器打開介面（Windows 也可以直接雙擊 lss.exe）
```

介面可以做的事：第一次設定（貼上 GitHub repo 網址）、安裝／更新／移除／固定 skill、查看 SKILL.md 與安全掃描結果、選擇這台要給哪些 agent、推送／拉取、開關自動推送、背景同步與自動更新、健康檢查。

- 安裝的來源裡有好幾個 skill 時，會列出清單讓你勾選要裝哪幾個。
- 安裝完會告訴你同步到了哪些 agent；有 agent 沒放進去（例如資料夾裡已有同名的 skill）也會說明原因。
- 打開介面時會在背景檢查 skills 有沒有新版，有新版的會標「有新版」。
- 打開介面時會檢查 lss 本身有沒有新版，可以直接按「更新」。
- 指令失敗時，先用正體中文說明原因，再附上英文原文。

介面用 [Balsa UI](https://balsa-ui.com) 的元件寫成，原始碼在 `web/`。

介面只在本機（127.0.0.1）提供，網址帶有每次啟動隨機產生的金鑰，其他網站無法操作它。

## 快速開始（指令版）

**第一台裝置**

```bash
# 1. 在 GitHub 建一個空的 private repo，例如 my-skills
lss init --repo https://github.com/<you>/my-skills.git --name mac-mini

# 2. 把電腦上已經有的 skills 收進來（會先備份原檔）
lss import

# 3. 安裝新的 skills
lss install anthropics/skills --skill pdf,docx      # 從多 skill 的 repo 挑
lss install https://github.com/anthropics/skills/tree/main/skills/xlsx
lss install ~/Downloads/team-skills.zip              # 從電腦裡的 zip 裝（介面上可以直接拖進來）
lss new my-checklist                                  # 自己寫一個

# 4. 推上 GitHub，並開啟自動同步
lss push
lss config auto-push on      # 之後每次變更自動推送
lss schedule on              # 每 30 分鐘在背景自動拉取
```

**第二台裝置（例如公司 Windows 11）**

```powershell
lss init --repo https://github.com/<you>/my-skills.git --name work-pc
lss schedule on
```

所有 skills 會出現在這台偵測到的 agent 裡，之後兩台會自動保持同步。

## 指令

| 指令 | 說明 |
|---|---|
| `lss` / `lss ui` | 打開操作介面。已經開著就直接打開那一個；從開始選單、「應用程式」或雙擊打開時在背景執行，不會留終端機視窗，要停止就在設定頁按「關閉 lss」 |
| `lss ui --background` | 在背景打開介面，訊息寫在 `~/.lss/logs/ui.log` |
| `lss init [--repo URL] [--name 名稱] [--mode auto\|link\|copy]` | 建立或 clone hub，註冊這台裝置，偵測已安裝的 agent |
| `lss install <來源> [--skill a,b \| --all] [--ref tag] [--name 新名稱] [--target claude,codex] [--allow-risky]` | 安裝 skill。來源可為 `owner/repo`、`owner/repo/子路徑`、`owner/repo@v1`、GitHub tree URL、任何 git URL、本機資料夾、`.zip` 檔。一包裡有幾個沒通過檢查時，其他的照裝，沒裝的會列出原因 |
| `lss update [名稱...] [--check]` | 從來源更新；同一個 repo 只 clone 一次。`--check` 只檢查不更新 |
| `lss remove <名稱...>` | 從 hub 移除，並從所有 agent 資料夾清掉 |
| `lss list` | 列出 skills 與來源、commit |
| `lss pin / unpin <名稱>` | 固定版本，`update` 會跳過 |
| `lss new <名稱>` | 在 hub 建立新的 skill 範本 |
| `lss import [--dry-run]` | 把 agent 資料夾裡還沒被管理的 skills 收進 hub（原檔備份到 `~/.lss/backups/`） |
| `lss import --then-remove <名稱...>` | 把指定的、不是 lss 管的 skill 從 agent 資料夾移到 `~/.lss/backups/`，**不放進 hub**、不會推上 GitHub。一定要指名，不會批次處理。hub 已有同名但內容不同的，你那份也會先備份，再由 hub 的版本接手 |
| `lss remote [網址] [--replace]` | 看或修改同步用的 GitHub repo。空的 repo 會整份搬過去；同一份紀錄（例如 repo 改名）只換網址；已經有另一套 skills 時要加 `--replace`，這台的 hub 會先備份 |
| `lss reattach [來源]` | 幫「來源不明」的 skill 找回來源（v0.3.3 以前安裝一整包中途失敗會留下這種 skill）。不給來源就到裝過的來源找 |
| `lss audit [名稱...]` | 安全掃描（install、update、import 時也會自動執行） |
| `lss sync [--dry-run] [--force]` | 把 hub 部署到這台的 agent 資料夾 |
| `lss targets` | 列出 agent 與啟用狀態 |
| `lss targets enable\|disable <名稱...>` | 這台裝置要／不要同步給某個 agent |
| `lss targets path <名稱> <資料夾>` | 這台裝置自訂某 agent 的 skills 路徑（`default` 還原） |
| `lss targets mode <auto\|link\|copy\|default> [名稱]` | 部署方式 |
| `lss exclude / include <skill...>` | 某個 skill 不要放在這台裝置 |
| `lss push [-m 訊息]` / `lss pull` | 與 GitHub 同步。兩台改了同一個 skill 時，加 `--keep-mine <名稱,...>`（用這台的）或 `--keep-theirs <名稱,...>`（用 GitHub 的） |
| `lss config auto-push on\|off` | 每次變更後自動推送 |
| `lss config auto-update daily\|weekly\|12h\|off` | 讓這台電腦在拉取時定期從 GitHub 更新 skills，並推送給其他電腦。整個 hub 只會有一台負責，避免兩台同時更新 |
| `lss schedule on [--every 30m] \| off \| status` | 背景定時拉取（macOS launchd、Windows 工作排程器、Linux systemd／cron） |
| `lss status` | hub 與 GitHub 的差距、sync 會改什麼 |
| `lss devices` | 所有已註冊裝置 |
| `lss self-update [--check]` | 更新 lss 本身到 GitHub 上的最新版（先驗證檢查碼） |
| `lss doctor` | 檢查 git、遠端、symlink 能力、資料夾權限、跨平台檔名問題 |

## 安全掃描

`install`、`update`、`import` 會先掃描 skill 的所有文字檔，發現**高風險**內容就停下來，要你看過後加 `--allow-risky` 才會安裝：

- 下載後直接執行（`curl … | sh`、`irm … | iex`、`base64 -d … | sh`）
- 刪除整個家目錄或根目錄、reverse shell
- 讀取 SSH 金鑰、AWS／GitHub 憑證、瀏覽器密碼檔，或用 curl 上傳檔案
- 要 agent「忽略先前指示」「不要告訴使用者」等提示詞注入
- 看不見的 Unicode 字元（零寬字元、文字方向控制字元）

`update` 只會為**新出現**的高風險內容停下來：同一個檔案裡一模一樣的整行，如果已安裝的版本就有，不會再擋一次，但仍會列出來。

**中風險**只提醒不阻擋：`sudo`、`chmod 777`、修改 shell 設定檔、建立排程、Markdown 裡藏在 `<!-- -->` 的長段文字等。這是樣式比對，不是沙箱：能擋下常見、明顯的狀況，但可能漏掉，也可能誤判。

## 專案 skills（跟著程式碼 repo 走）

```bash
cd my-project
lss init -p --target claude,copilot     # 建立 .lss/
lss install -p anthropics/skills --skill webapp-testing
git add .lss .claude/skills .github/skills && git commit -m "Add project skills"
```

專案 skills 存在 `.lss/`，以**複製**方式放進各 agent 的專案資料夾（`.claude/skills`、`.agents/skills`、`.github/skills` …），所以可以直接 commit，隊友不裝 lss 也能用，在 Windows 上也不會有 symlink 問題。lss 在專案模式下不會替你 commit。

## 支援的 agent

| 名稱 | Agent | 預設 skills 資料夾 |
|---|---|---|
| `claude` | Claude Code | `~/.claude/skills` |
| `codex` | OpenAI Codex CLI | `~/.agents/skills` |
| `agents` | 通用 `~/.agents`（Codex、Amp 等） | `~/.agents/skills` |
| `gemini` | Gemini CLI | `~/.gemini/skills` |
| `copilot` | GitHub Copilot CLI | `~/.copilot/skills` |
| `cursor` | Cursor | `~/.cursor/skills` |
| `opencode` | OpenCode | `~/.config/opencode/skills` |
| `windsurf` | Windsurf | `~/.codeium/windsurf/skills` |
| `xcode-claude` | Xcode 內建的 Claude Agent（僅 macOS） | `~/Library/Developer/Xcode/CodingAssistant/ClaudeAgentConfig/skills` |
| `xcode-codex` | Xcode 內建的 Codex（僅 macOS） | `~/Library/Developer/Xcode/CodingAssistant/codex/skills` |

`~` 在 Windows 是 `%USERPROFILE%`。路徑在 hub 裡一律以 `~/...` 形式儲存，到各裝置才轉成本機路徑。多個 agent 共用同一資料夾時（如 `codex` 與 `agents`），只會部署一次。標「僅 macOS」的 agent 在 Windows、Linux 上不會出現，hub 裡啟用了也只有 Mac 會部署。

## 跨平台設計重點

- **skill 名稱**只允許小寫英數與單一連字號：macOS、Windows 檔案系統不分大小寫，`PDF` 和 `pdf` 會撞名。
- 安裝與 `doctor` 會檢查 **Windows 不允許的檔名**（`<>:"|?*`、`CON`/`AUX` 等保留名、結尾的點或空白）與只差大小寫的檔名。
- hub 設定 `core.autocrlf=false` 並寫入 `.gitattributes`（`* text=auto eol=lf`），同一個 skill 在每台電腦的內容位元組都一樣。
- **只動自己管理的東西**：symlink/junction 指向 hub、或複製的資料夾內有 `.lss-managed` 標記，才會被更新或刪除。你手動放在 `~/.claude/skills` 的 skill 永遠不會被覆蓋；同名衝突時會略過，`--force` 才會先備份到 `~/.lss/backups/` 再取代。
- **兩台電腦更新了同一個 skill** 時，推送或拉取會自動合併，採用較晚更新的那一版（有一台剛固定版本就用固定的那版）；兩邊的紀錄都留在 git 歷史裡。手動改過的內容不會自動取捨：介面會列出兩份的差異，讓你按「用這台的」或「用 GitHub 的」；終端機用 `lss push --keep-mine <名稱,...>` 或 `--keep-theirs <名稱,...>`。
- 複製模式用內容雜湊判斷是否需要更新（忽略 CRLF 差異）。

## 開發

```bash
go test ./...                          # 含兩台模擬裝置透過 git 同步的端對端測試
scripts/build-release.sh v0.1.0        # 打包 6 個平台到 dist/
```

操作介面在 `web/`（Vue 3 + Balsa UI），建置結果 commit 在 `internal/app/ui/dist`，所以編譯 lss 不需要 Node。改了介面要執行 `cd web && npm ci && npm run build`，並把 dist 一起 commit（CI 會檢查）。詳見 `web/README.md`。

CI 在 Ubuntu、macOS、Windows 三個平台跑完整測試，並用真的安裝腳本安裝、測試背景排程。推送 `v*` tag 會自動建立 GitHub Release。

## 和 skillshare 一起用

可以同時安裝，不用刪掉 skillshare：

- skillshare 預設的 `merge` 模式是一個 skill 一個連結，lss 也一樣，兩邊各管各的；名稱撞到時 lss 會跳過，不覆蓋。
- skillshare 的 `symlink` 模式會把整個 `~/.claude/skills` 連到它自己的資料夾。lss 偵測到這種資料夾會停下來、不寫入，`lss doctor` 也會標出來。要嘛把 skillshare 改成 `merge` 模式（`skillshare target claude --mode merge`），要嘛先讓 lss 部署到別的資料夾試用（`lss targets path claude C:\lss-test`）。
- 想整個換成 lss：先 `lss import` 收進現有的 skills，再 `skillshare target claude --skills=false` 暫停 skillshare 對 Claude Code 的同步（之後 `--skills=true` 可恢復），最後 `lss sync`。

## 發佈新版本

把 `VERSION` 檔改成新版號（例如 `v0.2.0`）並合併到 main，GitHub Actions 會自動建立同名標籤、跑測試、編譯 6 個平台的執行檔、Mac 的 .pkg、Windows 的 .msi 和雙擊安裝檔，發佈成 Release。也可以直接推 `v*` 標籤。

## 授權

MIT，見 [LICENSE](LICENSE)。專案內附的 `.lss/skills/` 等第三方 skill 依其各自授權。
