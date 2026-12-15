# lets-skill-sync (`lss`)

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

目前從原始碼建置（需要 Go 1.24+ 與 git）：

```bash
go install github.com/letswritetw/lets-skill-sync/cmd/lss@latest
```

Windows 需先安裝 [Git for Windows](https://git-scm.com/download/win)；macOS 可用 `xcode-select --install` 取得 git。

GitHub 驗證沿用你電腦上 git 的設定（`gh auth login && gh auth setup-git`、Git Credential Manager 或 macOS 鑰匙圈），`lss` 本身不存任何 token。

## 快速開始

**第一台裝置**

```bash
# 1. 在 GitHub 建一個空的 private repo，例如 my-skills
lss init --repo https://github.com/<you>/my-skills.git --name mac-mini

# 2. 安裝 skills
lss install anthropics/skills --skill pdf,docx      # 從多 skill 的 repo 挑
lss install https://github.com/anthropics/skills/tree/main/skills/xlsx
lss install ./my-local-skill                          # 本機資料夾
lss new my-checklist                                  # 自己寫一個

# 3. 推上 GitHub
lss push
```

**第二台裝置（例如公司 Windows 11）**

```powershell
lss init --repo https://github.com/<you>/my-skills.git --name work-pc
```

就這樣，所有 skills 會出現在這台電腦偵測到的 agent 裡。之後日常就是：

```bash
lss pull     # 拿別台裝置的變更並部署
lss push     # 把這台的變更推上去
```

## 指令

| 指令 | 說明 |
|---|---|
| `lss init [--repo URL] [--name 名稱] [--mode auto\|link\|copy]` | 建立或 clone hub，註冊這台裝置，偵測已安裝的 agent |
| `lss install <來源> [--skill a,b \| --all] [--ref tag] [--name 新名稱] [--target claude,codex]` | 安裝 skill。來源可為 `owner/repo`、`owner/repo/子路徑`、`owner/repo@v1`、GitHub tree URL、任何 git URL、本機資料夾 |
| `lss update [名稱...] [--check]` | 從來源更新；同一個 repo 只 clone 一次 |
| `lss remove <名稱...>` | 從 hub 移除，並從所有 agent 資料夾清掉 |
| `lss list` | 列出 skills 與來源、commit |
| `lss pin / unpin <名稱>` | 固定版本，`update` 會跳過 |
| `lss new <名稱>` | 在 hub 建立新的 skill 範本 |
| `lss sync [--dry-run] [--force]` | 把 hub 部署到這台的 agent 資料夾 |
| `lss targets` | 列出 agent 與啟用狀態 |
| `lss targets enable\|disable <名稱...>` | 這台裝置要／不要同步給某個 agent |
| `lss targets path <名稱> <資料夾>` | 這台裝置自訂某 agent 的 skills 路徑（`default` 還原） |
| `lss targets mode <auto\|link\|copy> [名稱]` | 部署方式 |
| `lss exclude / include <skill...>` | 某個 skill 不要放在這台裝置 |
| `lss push [-m 訊息]` / `lss pull` | 與 GitHub 同步 |
| `lss status` | hub 與 GitHub 的差距、sync 會改什麼 |
| `lss devices` | 所有已註冊裝置 |
| `lss doctor` | 檢查 git、遠端、symlink 能力、資料夾權限、跨平台檔名問題 |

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

`~` 在 Windows 是 `%USERPROFILE%`。路徑在 hub 裡一律以 `~/...` 形式儲存，到各裝置才轉成本機路徑。多個 agent 共用同一資料夾時（如 `codex` 與 `agents`），只會部署一次。

## 跨平台設計重點

- **skill 名稱**只允許小寫英數與單一連字號：macOS、Windows 檔案系統不分大小寫，`PDF` 和 `pdf` 會撞名。
- 安裝與 `doctor` 會檢查 **Windows 不允許的檔名**（`<>:"|?*`、`CON`/`AUX` 等保留名、結尾的點或空白）與只差大小寫的檔名。
- hub 設定 `core.autocrlf=false` 並寫入 `.gitattributes`（`* text=auto eol=lf`），同一個 skill 在每台電腦的內容位元組都一樣。
- **只動自己管理的東西**：symlink/junction 指向 hub、或複製的資料夾內有 `.lss-managed` 標記，才會被更新或刪除。你手動放在 `~/.claude/skills` 的 skill 永遠不會被覆蓋；同名衝突時會略過，`--force` 才會先備份到 `~/.lss/backups/` 再取代。
- 複製模式用內容雜湊判斷是否需要更新（忽略 CRLF 差異）。

## 開發

```bash
go test ./...                      # 含兩台模擬裝置透過 git 同步的端對端測試
GOOS=windows go build ./cmd/lss    # 交叉編譯
```

CI 在 Ubuntu、macOS、Windows 三個平台跑完整測試。
