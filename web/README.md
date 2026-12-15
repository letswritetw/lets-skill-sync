# lss 的操作介面

Vue 3 + TypeScript + Tailwind CSS 4，元件全部來自 [Balsa UI](https://balsa-ui.com)
（`src/components/ui/`，用 Balsa CLI 安裝的原始碼；規則見 `AGENTS.md`）。

建置結果輸出到 `../internal/app/ui/dist`，並 commit 進 repo，由 Go 的 `embed`
包進 `lss` 執行檔，所以安裝或編譯 lss 都不需要 Node。

```sh
cd web
npm ci
npm run build        # 型別檢查 + 建置到 internal/app/ui/dist
```

改了 `web/src` 一定要重新建置並一起 commit；CI 會檢查 dist 和原始碼一致。

開發時可以接上正在跑的 lss：先執行 `lss ui --no-open --port 18765`，
再執行 `npm run dev`，用 lss 印出網址裡 `#` 後面的 token 打開
`http://localhost:5173/#<token>`（vite.config.ts 會把 `/api` 轉給 lss）。
