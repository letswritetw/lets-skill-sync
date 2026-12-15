# Roadmap

## 第一階段：skills（已完成）

安裝、更新、移除、固定版本、每裝置 agent 設定、透過 GitHub push/pull、跨 macOS / Windows / Linux 部署。

延伸（已完成）：一行安裝與自動 release、`lss import`、安全掃描、自動推送與背景排程、專案 skills、本機網頁操作介面。

## 第二階段：MCP 同步（設計草案，尚未實作）

### 目標

在 hub 定義一次 MCP server，`lss sync` 時寫進每個 agent 各自的 MCP 設定檔。

### hub 結構延伸

```
hub/
  mcp/<server>.yaml     一個 server 一個檔案（沿用「一檔一項目」避免衝突的原則）
```

```yaml
# mcp/github.yaml
transport: http            # stdio | http
url: https://api.githubcopilot.com/mcp/
headers:
  Authorization: "Bearer ${GITHUB_TOKEN}"   # 只存變數參照，不存值
targets: [claude, codex]   # 可省略 = 全部
```

```yaml
# mcp/filesystem.yaml
transport: stdio
command: npx
args: ["-y", "@modelcontextprotocol/server-filesystem", "~/Documents"]
# 每個 OS 可覆寫（Windows 上 npx 常需要 cmd /c）
os:
  windows:
    command: cmd
    args: ["/c", "npx", "-y", "@modelcontextprotocol/server-filesystem", "~/Documents"]
```

### 關鍵設計決策（待確認）

1. **機密不進 git**：hub 只存 `${VAR}`；實際值放在各裝置的 `~/.lss/secrets.env`（不 commit），或由系統鑰匙圈（macOS Keychain / Windows Credential Manager）提供。
2. **只合併、不覆蓋**：agent 設定檔裡使用者自己加的 server 要保留；lss 只管理自己寫入的項目（以名稱前綴或旁邊的狀態檔記錄）。
3. **寫入前備份**到 `~/.lss/backups/`，並支援 `lss sync mcp --dry-run` 顯示差異。
4. **格式轉換**：各 agent 的設定格式不同（JSON / TOML / YAML、`mcpServers` / `mcp_servers` 鍵名、`url` / `httpUrl` 欄位），需逐一寫 adapter。
5. **匯入**：`lss mcp import` 從現有 agent 設定檔讀出 server，轉存到 hub。

### 各 agent MCP 設定位置（實作前需逐一核對官方文件）

| Agent | 全域設定檔 | 依據 |
|---|---|---|
| Claude Code | `~/.claude.json`（user scope） | runkids/skillshare `internal/mcp/entry_changes.go` 註解 |
| Gemini CLI | `~/.gemini/settings.json`，鍵 `mcpServers`，遠端用 `httpUrl` | runkids/skillshare `internal/mcp/clients.go` |
| Copilot CLI | `~/.copilot/mcp-config.json`，鍵 `mcpServers` | 同上 |
| Codex CLI | 來源未涵蓋，需查官方文件 | — |
| Cursor | 來源未涵蓋，需查官方文件 | — |
| VS Code | 來源未涵蓋，需查官方文件 | — |
