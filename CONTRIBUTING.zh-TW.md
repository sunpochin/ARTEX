# 貢獻指南

[English](CONTRIBUTING.md) · [Deutsch](CONTRIBUTING.de.md) · [日本語](CONTRIBUTING.ja.md) · [Русский](CONTRIBUTING.ru.md) · [繁體中文（台灣）](CONTRIBUTING.zh-TW.md)

> 本文件為 [CONTRIBUTING.md](CONTRIBUTING.md) 的繁體中文（台灣）翻譯。如內容有差異，以英文版為官方基準。

## 首次貢獻

- **分享回饋。** 先查看[未關閉的 Issue](https://github.com/BaaRai/ARTEX/issues)，確認是否已有相同問題或提案，並在該處補充新細節。若是新想法，請說明你原本想達成什麼目標，以及怎樣能讓操作更順手。
- **回報問題。** 請附上簡短的重現步驟與相關環境資訊。若是 UI 問題，去敏後的截圖與瀏覽器版本會有幫助。張貼前請移除憑證、私有 URL 與敏感任務資料。
- **回報安全性問題。** 請勿為漏洞開啟公開 Issue；請依照 [SECURITY.zh-TW.md](SECURITY.zh-TW.md) 的步驟進行私下回報。
- **送出小幅變更。** 文件修正或聚焦的 UI 改進很適合作為開始。請先查看[開啟中的 Pull Request](https://github.com/BaaRai/ARTEX/pulls) 避免重複工作，並在 PR 中提及相關 Issue，方便讀者查找討論脈絡。

## Pull Request

- **每位貢獻者最多同時開啟 7 個 Pull Request。** 儲存庫透過 GitHub 的 PR 建立上限強制執行此限制（包含 Draft）：達到上限時，請先關閉或合併其中一個再開新 PR。審核為人工逐一處理，批次送出太多會讓佇列難以管理，反而拖慢包含你在內的所有人。若還有更多變更排隊，請開一個 Issue 列出它們，並等候目前的 PR 審核完成。
- **每個 PR 聚焦單一變更。** 若一項變更包含多個獨立部分，請拆成少量 PR，並在各自說明中標明與其他部分的相依關係。
- **保持每個 PR 易於審核。** 拆分獨立部分並說明彼此相依關係。目標是每個 PR 包含一項連貫的變更，而非任意的行數上限。大型機械性變更（在地化檔案、文件、自動產生程式碼、測試固定資料）只要有 key 對齊檢查、schema 檢查或測試可供驗證即可；請在說明中寫明驗證方式。若 PR 太大而無法可靠審核或稽核，會被加上 `feature` 標籤暫緩，並請你依子系統拆分。PR 是審核的單位，而非功能的單位。
- **安全性、並行與資料庫變更須保持精簡。** 這類變更會逐行審核，並在合併前執行自動化稽核；請及早拆分，讓高風險部分保持隔離。
- **每個 PR 都會獲得首次回覆。** 暫緩的 PR 會保持開啟；請處理拆分要求後再重新請求審核。重複或被取代的 PR 會在關閉時說明原因，並註明取代它的 PR 編號。
- **重複工作採先到先得。** 當兩個以上的 PR 處理同一個 Issue 或同一個修復時，最早開啟的 PR 會先獲得機會。我們會將審核意見張貼在該 PR 上，讓原作者有時間處理。只有當較早的 PR 被棄置或無法修復時，才會合併較晚的重複 PR，或由維護者另開替代 PR。若取代原 PR，我們會在關閉留言中說明並標註原作者。
- **描述變更內容。** 說明問題、行為變化與你執行過的測試。沒有描述的 Pull Request 會被要求修改。
- **保持開啟「Allow edits by maintainers」。** 從個人 fork 送出 PR 時，請勾選允許維護者編輯，方便維護者直接修正小衝突或做微幅潤飾，減少來回溝通。
- **請勿編輯 `CHANGELOG.md`。** 維護者會在發布時更新變更日誌；保持 `CHANGELOG.md` 不變可避免在 `main` 快速變動時產生不必要的合併衝突。
- **模型供應商支援保持通用。** 任何相容 OpenAI 或 Anthropic 的端點都可透過模型設定檔運作；供應商便利功能以中性預設（名稱與 Base URL）或文件配方呈現，不加入廠商標誌、促銷代碼、寫死的廠商端點或特定廠商的環境變數。新的通訊格式（wire format）需要 schema 遷移、設定檔讀寫測試與即時連線測試。

## 檢查 Web 應用程式

請使用 Node 22，並從儲存庫根目錄執行 `bash scripts/verify.sh --web-only --keep-going`。這會檢查 TypeScript 並執行 `web/package.json` 中的每個 `test:*` 腳本。失敗摘要會提供重跑個別失敗項目的指令。省略 `--keep-going` 則會在第一個失敗處停止。

加上 `--full` 可執行 Biome 與靜態建置。執行 Biome 請使用 LF 換行符號的 checkout，靜態建置則使用 POSIX shell。若要重現乾淨的 CI 安裝，請先執行 `(cd web && npm ci)`。除非 lockfile 較新，否則驗證腳本會重用既有的 `web/node_modules`。

在記憶體受限的主機（< 4 GiB RAM）上，請於 `web/` 中以 `NEXT_BUILD_CPUS=1 npm run build:static` 限制建置 worker 數量；若要在本機快速平行執行所有 Web 單元測試套件，請於 `web/` 中執行 `node scripts/run-tests.mjs`。

每新增一個 `test:*` 腳本，請同步在 `.github/workflows/ci.yml` 的 `web` job 中加入對應的 `npm run test:…` 步驟。執行 `bash scripts/test-verify.sh` 可在不安裝相依套件的情況下，確認本機與 CI 指令一致。

## 檢查 Go 相依套件

主要 CI job 與發行建置會使用 `go.mod` 中指定的 Go 版本。建置前，CI 與 `scripts/verify.sh --go-only` 會執行 `go mod tidy -diff` 回報過期的模組檔案，並執行 `go mod verify` 檢查已下載的模組快取是否有異動。若第一項檢查出現差異，請使用專案指定的 Go 版本執行 `go mod tidy`，並一併檢視 `go.mod` 與 `go.sum` 的變更。若既有的 Windows checkout 中 `go.sum` 每一行都顯示為已變更，請改以 LF 換行符號儲存後再重新檢查。

在 Git Bash 或 WSL 中，若 `PATH` 裡找不到 `go`，`scripts/verify.sh` 會嘗試呼叫 `go.exe`；若找不到 `gofmt`，則會嘗試呼叫 `gofmt.exe`。若要覆寫其中任一選擇，請將 `GO_CMD` 或 `GOFMT_CMD` 設為不含參數的可執行檔名稱或路徑。例如，明確指定 Windows 工具：

```bash
GO_CMD=go.exe GOFMT_CMD=gofmt.exe bash scripts/verify.sh --go-only
```

## 更新 Docker 映像檔 Pin 值

`Dockerfile` 與 `docker-compose.yml` 中的 PostgreSQL 服務皆使用可讀標籤後方接 digest 的形式。請定期檢視這些 pin 值以取得上游安全性更新。更新 pin 值時，請執行 `docker buildx imagetools inspect <image>:<tag>` 並使用最上層的 index digest。提出更新前，請確認該 index 包含 `linux/amd64` 與 `linux/arm64`。請在 PR 中記錄舊與新的 digest，方便審核者驗證變更。

## Issue

- 每個 Issue 僅限一個問題。請附上版本或 commit、你執行的指令以及預期的結果。

## 安全性

- 請勿為 ARTEX 本身的漏洞開啟公開 Issue。請遵循[私下回報說明](SECURITY.zh-TW.md#回報漏洞)。
