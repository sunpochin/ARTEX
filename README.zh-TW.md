<div align="center">

<img src="web/public/logo.svg" width="84" alt="ARTEX logo" />

# ARTEX

**保留證據的自動化滲透測試平台。**


自託管的多 Agent 攻擊性安全平台。由 Planner 規劃探索方向、Worker 執行真實工具，
每一項發現都與證明它的資產與 HTTP 流量緊密綁定。

[![Release](https://badgen.net/github/release/BaaRai/ARTEX?label=release&color=6b34db)](https://github.com/BaaRai/ARTEX/releases)
[![Downloads](https://img.shields.io/github/downloads/BaaRai/ARTEX/total?color=6b34db)](https://github.com/BaaRai/ARTEX/releases)
[![License](https://img.shields.io/github/license/BaaRai/ARTEX?color=6b34db)](LICENSE)
[![X](web/public/x-badge.svg)](https://x.com/racem_m3lm)
[![CI](https://github.com/BaaRai/ARTEX/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/BaaRai/ARTEX/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/BaaRai/ARTEX?color=6b34db)](go.mod)
[![Discord](https://img.shields.io/badge/Discord-join%20the%20server-5865F2?logo=discord&logoColor=white)](https://discord.gg/VKyvMTcgXh)

[快速開始](#快速開始) · [安裝指南](INSTALL.zh-TW.md) · [截圖](#截圖) · [運作原理](#運作原理) · [安裝](#安裝) · [設定](#設定) · [安全性](SECURITY.zh-TW.md)

[![Join us on Discord](https://img.shields.io/badge/JOIN%20US%20ON-DISCORD-5865F2?style=for-the-badge&logo=discord&logoColor=white)](https://discord.gg/VKyvMTcgXh) [![Follow me on X](web/public/x-badge-big.svg)](https://x.com/racem_m3lm)

</div>

---

> 本文件為 [README.md](README.md) 的繁體中文（台灣）翻譯。如內容有差異，以英文版為官方基準。

ARTEX 是一個自託管、由 LLM 驅動的滲透測試平台。它並非只是包在掃描器外層的聊天介面：Planner 會將目標拆解為意圖（intent），Worker 以真實工具執行，結果會寫回**兩張相互連結的圖譜**——一張記錄你對目標的已知資產，一張記錄測試目前的推進過程。每一項發現都能附上佐證的擷取請求與回應，而每個自主操作都會通過範圍規則、核准閘門與預算控管。

- **主動探索，而非只會聊天。** 目標拆解、意圖派發、Worker 執行與結果寫回形成閉環，持續推進直到目標獲得證實。
- **雙圖譜，單一稽核軌跡。** 共用資產圖譜說明*目標存在哪些資產*；各任務的探索圖譜說明*嘗試過什麼、產生了什麼以及原因*。錨點（anchor）將兩者連結起來。
- **附帶證據的發現。** 錄製型 MITM 代理伺服器與瀏覽器擴充功能會擷取真實流量；發現、證據引文與重測都會綁定至精確的請求／回應。
- **有煞車機制的自主執行。** 人機協作（human-in-the-loop）核准、argv 前綴規則、範圍／拒絕閘門、Token 與回合數預算、目標雜訊控制器，以及工具輸出的提示詞注入邊界框定。
- **自託管且不綁定特定模型。** 單一 Go 執行檔內嵌 Next.js UI，搭配 PostgreSQL、你自己的 Anthropic／OpenAI 相容端點，或本機 Ollama。

---

> **第一次安裝 ARTEX 嗎？** [INSTALL.zh-TW.md](INSTALL.zh-TW.md) 包含三行指令的 Docker 部署、使用 setup token 首次登入，以及最常見安裝錯誤的排解方式。

## 快速開始

```bash
git clone https://github.com/BaaRai/ARTEX.git
cd ARTEX
cp .env.example .env            # set POSTGRES_PASSWORD, ARTEX_RUNNER_TOKEN (and optionally an LLM key)
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d            # starts PostgreSQL, the panel and the runner
```

`artex-worker` 與 `artex-egress-proxy` 映像檔屬於 build-only 服務：Runner 會在執行任務時透過 Docker socket 為每個任務建立容器實例。直接執行 `docker compose up -d --build` 不會建置它們，導致全新安裝的第一個任務會因 `No such image: artex-egress-proxy:local` 而失敗（#900）。

開啟 **http://localhost:8787**。首次造訪時，`/setup` 會要求輸入啟動時印出的一次性 setup token：

```bash
docker compose logs artex | grep "Setup token"
```

> **在 Windows 或 macOS 的 Docker Desktop 上**，請額外疊加 Desktop 覆寫檔以確保 Agent 隔離有效：先執行上方兩個 build 指令，再以 `docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d` 啟動。若缺少它，`artex` 容器會在隔離自我測試上陷入重啟迴圈。詳見 [Windows 與 macOS 上的 Docker Desktop](#windows-與-macos-上的-docker-desktop)。

> 多架構發行映像檔（`linux/amd64`、`linux/arm64`）已發布至 GitHub Container Registry 的 `ghcr.io/baarai/artex`；`0.7.1` 及之後版本支援匿名拉取。關於拉取預先建置映像檔以及其他安裝方式（腳本、執行檔、原始碼、發行封存檔），請參閱[安裝](#安裝)。

---

## 多供應商 Worker

在 **System → LLM** 中設定你要使用的設定檔。開始任務前，在 **System → Settings** 中將並行 Worker 數量設為至少 **2**（該數量會套用至之後啟動的任務）。在 **System → Agents → Worker** 中，將模型維持為跟隨任務；固定的 Worker 模型會優先於輪替機制。

建立任務時，在 **LLM config chain** 中選取兩個設定檔、排列順序，並開啟 **Enable multi-LLM worker rotation**。若要修改既有任務，請開啟該任務的 LLM 設定控制項，切換開關或調整設定檔順序後儲存。

輪替會依序將連續的 Worker 意圖指派給 A、B、A、B，而不受完成順序影響。不同的意圖可在不同供應商上同時執行；每個意圖在未發生容錯移轉（failover）前都會維持原先選定的供應商。Planner 與其他未綁定的角色會繼續使用任務當前的設定檔。關閉輪替即恢復為依序的任務層級容錯移轉。被排除的供應商會被略過，因此原本釘選在已耗盡設定檔的意圖會退回任務當前設定檔而非重試它；輪替仍會循環整個清單，不會繞過失效的供應商重新平衡。儲存設定檔鏈會重設它們的失敗狀態。變更不會中斷進行中的呼叫。伺服器重啟後輪替游標會從頭開始，且儲存設定檔鏈不會重設游標；但設定檔順序與開關狀態會持續保存。

建立任務與 `PUT /api/tasks/{id}/llm` API 接受 `llm_rotate: true` 以及有序的 `llm_profile_ids`。更新時若省略 `llm_rotate`，則會保留其原有值。

## 截圖

| 任務 | 發現 |
| :---: | :---: |
| ![Tasks](screenshots/tasks.png) | ![Findings](screenshots/findings.png) |

| 任務執行：工作階段與工具呼叫 | 探索圖譜 |
| :---: | :---: |
| ![Execution](screenshots/sessions.png) | ![Exploration graph](screenshots/graph.png) |

| 資產覆蓋率圖譜 | 流量錄製 |
| :---: | :---: |
| ![Asset coverage graph](screenshots/assets_test.png) | ![Traffic](screenshots/traffic.png) |

| 人機協作聊天 | 攔截核准 |
| :---: | :---: |
| ![Chat](screenshots/chat.png) | ![Interception](screenshots/intercept.png) |

<details>
<summary>更多截圖（資產、Agent、LLM、日誌）</summary>

| 資產 | Agent 管理 |
| :---: | :---: |
| ![Assets](screenshots/assets.png) | ![Agent](screenshots/agents.png) |

| LLM 設定 | 後端日誌 |
| :---: | :---: |
| ![LLM](screenshots/llm.png) | ![Logs](screenshots/logs.png) |

</details>

---

## 運作原理

### 雙圖譜架構：探索圖譜 + 資產圖譜

ARTEX 將*目標是什麼*與*測試推進到哪裡*拆分為兩張由錨點連結的獨立圖譜：

- **資產圖譜（跨任務共用）。** `root_domain / subdomain / ip / service / app / endpoint` 的單一真相來源，歸屬於各公司。父子關係與去重複鍵由程式計算；Agent 僅提交原始觀察結果。
- **探索圖譜（每個任務獨立）。** 任務的推理與進度：由 `spawns / derived_from / yields / proves` 邊將 `goal / intent / fact / finding / hint` 節點串連成譜系鏈。
- **由錨點連結兩者。** `exploration_anchors(node_id, asset_id)` 將意圖、事實與發現繫結到具體資產：某個方向碰觸了哪些資產，以及哪些意圖測試過某項資產。這也是**資產測試覆蓋率**與覆蓋率圖譜的基礎。

```mermaid
flowchart LR
  subgraph EG["Exploration graph (per-task · advance chain)"]
    direction TB
    G["goal"]
    I1["intent A"]
    F1["fact"]
    I2["intent B"]
    FD["finding (vulnerability)"]
    G -->|spawns| I1
    I1 -->|yields| F1
    F1 -->|derived_from| I2
    I2 -->|proves| FD
  end
  subgraph AG["Asset graph (globally shared · source of truth)"]
    direction TB
    RD["root_domain"]
    SD["subdomain"]
    SV["service"]
    EP["endpoint"]
    RD --> SD --> SV --> EP
  end
  I1 -. anchor .-> SD
  F1 -. anchor .-> SV
  I2 -. anchor .-> EP
  FD -. anchor .-> EP
```

**Planner** 讀取探索圖譜、判斷目標，且僅在尚有未覆蓋方向時才派發意圖；**Worker** 認領單一意圖並執行，將資產／事實／發現寫回雙圖譜後結束。

### 引擎迴圈

引擎採用事件驅動：任何圖譜變動都會喚醒 Planner，Worker 認領並執行意圖，寫回結果後觸發下一輪，直到 `prove_goal` 結束任務。

```mermaid
sequenceDiagram
  autonumber
  participant EV as graph-change debounce
  participant P as planner
  participant FR as frontier intent queue
  participant W as worker
  participant PX as recording proxy
  participant DB as dual graphs + activity

  EV-->>P: wake up
  P->>DB: read situation (graph_overview prefetch + coverage/scope)
  P->>FR: dispatch 0..N intents (with asset_ids)
  Note over P,FR: most wake-ups dispatch 0 (no new direction means done)
  W->>FR: claimNext claims one intent
  W->>DB: fetch the raw assets of the intent's asset_ids
  W->>PX: real tool execution (Kali / Bash / HTTP)
  PX-->>W: response (fully traced + CA verified)
  W->>DB: write back fact / asset / finding + per-step activity
  DB-->>EV: graph change
  EV-->>P: wake again (closed loop)
```

### 持久攻擊鏈與共用 Worker 記憶

真實攻擊鏈是多步驟且具順序性的（找到注入點 → 取得憑證 → 橫向移動）。Planner 會為每個任務維護一份**跨喚醒保留的待辦清單（todolist）**：將攻擊鏈記錄一次後，僅在前置條件已被事實滿足時才派發下一步。

Worker 也能**搜尋彼此的執行軌跡**（`search_all_worker_traces`、`list_worker_traces`、`get_worker_trace`）。即使未成為正式事實的觀察結果（錯誤訊息、回應片段、隱藏參數），下一個 Worker 依然能重複利用，同時每個 Worker 仍受限於自己認領的意圖範圍內。

---

## 功能特色

### 證據導向，而非聊天日誌

- **錄製型 MITM 代理伺服器**（`:8788`）與自動產生的 CA：每一次 Bash／HTTP 工具呼叫都會留下軌跡，請求／回應證據也能綁定至發現。在沙箱模式下，Worker 經過代理的 HTTP(S) 流量同樣會被錄製：任務的 egress 代理會依任務範圍檢查每筆請求，再轉交給錄製代理（[docs/SANDBOX.md](docs/SANDBOX.md#traffic-capture-of-worker-commands)）。
- **瀏覽器擴充功能**（`extension/`）支援需要驗證的目標：登入一次（包含驗證碼、Email OTP、2FA）、擷取工作階段後，請求／回應會進入相同的流量儲存區。

  <details>
  <summary>使用流量擷取擴充功能</summary>

  - 從 `extension/` 載入未封裝的擴充功能（Chrome／Edge：開發人員模式 → 載入未封裝項目）；
  - 在彈出視窗設定你的 ARTEX URL 與 Token，然後在你要瀏覽的分頁按下 **Start capture**；
  - 正常操作網站；文字格式的請求／回應會分批送往所設定 ARTEX 伺服器的 `POST /api/traffic/ingest`（需驗證）。二進位內容（圖片、字型）會略過，內文上限截斷為 256 KiB，每批上限為 50 筆；
  - 擷取到的請求可能包含工作階段資料。請只擷取目標分頁，完成後按下 **Stop**，即使 System 設定中的流量擷取已關閉也一樣；
  - 若要同時進行雙帳號測試（搭配 `AuthMatrix` 的一般視窗 + 無痕視窗即時瀏覽器工作階段），請參閱 [docs/browser-sessions.md](docs/browser-sessions.md)。

  </details>
- **選用的共用瀏覽器（含即時畫面與接手控制）**（Function → Browser）：預設停用（每次 Agent 執行都會啟動獨立的私有無頭瀏覽器）。透過 `-shared-browser` 或 `ARTEX_SHARED_BROWSER=true` 啟用後，即可即時觀看瀏覽器畫面並在遇到驗證碼、Email／簡訊驗證碼、2FA 或登入時介入處理。系統不會套用任何反機器人偽裝旗標（不改寫 `AutomationControlled` 或 `HeadlessChrome` user-agent）：出現人工驗證挑戰時，操作工具會被拒絕，Agent 會透過 `ask_operator` 交接；按下 **Take over** 在畫面中完成操作，再按 **Hand back** 讓 Agent 在同一個分頁繼續執行（閒置的操作者鎖定或 `ask_operator` 暫停會在 `-shared-browser-lock-timeout`／`ARTEX_SHARED_BROWSER_LOCK_TIMEOUT` 後自動逾時，預設 `15m`）。共用瀏覽器預設以無頭模式執行。若需讓操作者在真實瀏覽器視窗完成互動式登入（MFA、SSO、WebAuthn、反自動化元件），請以 `-shared-browser-headed` 或 `ARTEX_BROWSER_HEADED=true` 啟動 ARTEX，並在伺服器主機提供 `DISPLAY`（掛載 X socket 或搭配 Xvfb + VNC／noVNC sidecar）。若 `DISPLAY` 為空，有頭模式會在啟動時直接失敗，而不會退回無頭模式。原生視窗不在 ARTEX 的接手鎖定控制內：在該視窗中的操作不會延長鎖定時間，按下 Hand back 也不會關閉該視窗。若原生互動期間必須讓 Agent 保持暫停，請使用網頁上的 Take over 控制。設定檔會依任務或聊天工作階段隔離於 `<data>/browser-profiles/<scope>`，CDP 透過 `--remote-debugging-pipe`（Unix）隔離在以單次執行 Token 驗證的伺服器代理後方，避免 Agent 的 `Bash` 直接操控 Chromium，且流量擷取只信任 ARTEX 錄製 CA 的 SPKI pin，不會停用憑證驗證。殘留風險：由於 Playwright MCP 與 Agent 的 `Bash` 以相同的執行器 UID 執行，執行期間同 UID 的 Agent 程序可以讀到 Playwright MCP `--cdp-endpoint` 參數中的單次執行 Token；但該 Token 會在執行結束後立即撤銷，Chromium 在 Unix 上不會綁定任何 TCP 連接埠，且伺服器 CDP 代理會在每個 HTTP 請求與 WebSocket 訊息上強制檢查操作者鎖定與有效租約，確保操作者接手機制不會被繞過。已知限制：在 Linux 上，共用瀏覽器與 Playwright MCP、`playwright-cli` 一樣會以 `--no-sandbox` 執行 Chromium。映像檔內不含 setuid 沙箱輔助程式（已移除 setuid 位元且面板以 `no-new-privileges` 執行），Docker 的預設 seccomp 設定檔也未授予執行器 user namespace。因此渲染程序的漏洞利用僅由容器與執行器 UID 隔離，而該 UID 可讀取所有任務的紀錄與工作區：請只開啟你願意暴露給該權限層級的頁面，並確保映像檔跟上 Chromium 安全性更新。當任務的 Agent 操作共用瀏覽器時，ARTEX 也會記錄頁面針對已核准主機請求了哪些 XHR、fetch、GraphQL、event stream 與 WebSocket 路由。`traffic_surface` 會將沒有錄製交易紀錄的項目列為 `browser_only`（例如被瀏覽器封鎖的請求）。僅有路由樣板與名稱會保留在記憶體中；設定 `ARTEX_CDP_HARVEST=off` 可關閉此功能。
- **已驗證發現**：發現帶有 POE 等級、驗證狀態與備註；唯有在綁定證明／回應與逐字證據引文支持時，發現才會標記為 `verified`。進行引文比對前會先解碼 gzip／deflate 內容。發現表格支援批次更新狀態，報告與匯出檔案也會在狀態旁顯示每項發現的證明強度。
- **流量重放**：開啟擷取到的交易，從流量詳細資訊重放錄製的請求（方法、URL、標頭與儲存的內文）；在僅載入內文預覽時，重放按鈕會保持停用。
- **漏洞重測迴圈**：專屬的 `retester` Agent 會搭配選用的修補版本／條件重新執行發現，記錄 `Still reproducible / Fixed / Cannot confirm`，並能自動將發現更新為 `Fixed`。原始證據與報告都會保留。
- **報告與匯出**：包含發現、證據與任務封存檔，流量快照會以加密方式靜態保存。

### 控管到位而不拖慢速度

- **攔截閘門**：每個工具呼叫都可設定需要人工核准，支援 `string`、`regex` 或 **argv 前綴**規則。argv 規則是由 1 到 8 個 token 組成的 JSON 陣列（僅限 Bash，例如 `["git","push"]`）；它僅比對單一簡單指令，且解析後的前綴須與模式完全相等。管線、清單、重導向、前綴指派、子 shell、背景工作、包裝程式與指令／參數替換皆不會比對；結構上會忽略旗標（`["git","push"]` 涵蓋 `git push --force`，但 `git -C /repo push` 不會比對到任何規則）。每次核准都會記錄決定者：`human`、`rule`、`model`、`system` 或 `turbo`。
- **範圍與目標閘門**：範圍列會定義覆蓋率分母；宣告範圍外的資產不會被探索。目標閘門（關聯公司或資產規則的任務預設開啟，其餘預設關閉；可於建立時或任務總覽設定）可以拒絕未經核准的宣告目標。它控管的是工具呼叫所宣告的目標，而非沙箱 Worker 的 socket（後者由沙箱 egress 清單決定）。每次切換都會連同操作者、用戶端位址以及前後設定值記錄在任務活動歷史中。
- **Turbo 模式**：每個任務獨立的開關，可在建立時或任務總覽設定。透過 Web UI 或 `POST /api/tasks` 建立的任務預設開啟；若要自行審核請求，請在表單中關閉，或傳送 `"turbo": false`。內建的 MCP 伺服器是例外：`artex_create_task` 預設關閉，除非呼叫時傳入 `turbo: true`。開啟期間，該任務的核准請求（目標核准與攔截核准）會自動接受，而非等待操作者。每筆核准都會走與操作者點擊相同的決策流程，並記錄為 `decided_by: turbo`；目標核准會如點擊一般為該任務釘選位址，不會建立規則或豁免。Turbo 並不是目標閘門開關：閘門仍維持開啟，被封鎖或拒絕規則擋下的目標或呼叫依然會被拒絕，沙箱 egress、平台豁免與所有其他網路控制也維持不變。Turbo 只會在 Task Scope 項目落入操作者已核准的範圍內時才予以核准：已核准網域的子網域、已核准網段內的位址或範圍、操作者已授權的公司。Agent 請求的其他任何範圍都會等待操作者處理，因為 Agent 會讀取由目標控制的內容，絕不能自行擴大測試範圍。另有兩類請求仍會等待操作者：符合或可能符合拒絕規則之指令的核准（該請求代表拒絕規則或優先於拒絕規則），以及針對持久化變更（自訂工具、MCP 伺服器、Skill）的內建核准。關閉 Turbo 會停止後續自動決定；已記錄的決定與釘選項目會保留至撤銷為止。每次切換都會如閘門切換般記錄在任務活動歷史中。
- **預算控管**：`ARTEX_TASK_BUDGET_TOKENS`／`ARTEX_TASK_BUDGET_TURNS` 限制整個任務（Planner 與 Worker）的用量；`ARTEX_INTENT_BUDGET_TOKENS`／`ARTEX_INTENT_BUDGET_TURNS` 限制單次 Worker 執行。接近上限時任務會進入強制收尾階段；剩餘預算不足以支應時不會啟動 Worker。常規 Planner 回合僅在剩餘預算足以覆蓋 Planner 預估與下一個 Worker 時才會啟動；超過任務預算加上保留額度後會略過最終目標判定，避免超額任務繼續花費。已寫入 `llm_usage` 的花費會在重啟後還原。已位於收尾保留額度內的任務只剩下該保留額度，因此重新喚醒的執行會進行收尾而非啟動另一個 Worker。每位 Worker 的成本預估會從預設值（50,000 tokens 與 10 回合）重新開始，直到此程序中有 Worker 完成執行為止。
- **雜訊控制器**：`ARTEX_NOISE_PROFILE=quiet|balanced|aggressive` 用於調整 ARTEX 送往目標的請求節奏（每主機速率、突發流量、並行上限、抖動、遇 429/503 退避、短暫 GET 快取）。設定後，Agent 也會針對已安裝的掃描器收到低速緩慢執行的旗標參數。
- **不可信輸出邊界（預設開啟）**：工具結果會以帶有 nonce 標籤的標記框定，讓模型將其視為資料而非指令。設定 `ARTEX_UNTRUSTED_BOUNDARY=0` 可停用。

### 資產與覆蓋率

- **覆蓋率帳本與力導向覆蓋率圖譜**：範圍內資產會標示為已測試或未測試，每個節點皆顯示關聯的意圖、事實與發現。
- **公司層級資產圖譜**：跨任務共用、由程式自動去重複，並具備網域 → 子網域 → 服務 → 端點的包含階層。
- **ScopeSentry 同步**：依專案或任務從 [ScopeSentry](https://github.com/Autumn-27/ScopeSentry) 實例拉取資產資料，並依公司範圍合併至資產圖譜供 Agent 探索。

  <details>
  <summary>從 ScopeSentry 同步</summary>

  - 在 **Asset Sync** 頁面輸入 ScopeSentry 位址與 API 金鑰；
  - 依**專案**或**任務**選取目標與資產類型（網域／子網域／IP／連接埠／站點／端點⋯⋯）；
  - 匯入：資料列會依公司資產範圍合併，成為資產圖譜的一部分。

  </details>
- **任務分類、樣板、關聯與封存**，方便進行可重複執行的測試作業。

### 平台

- **含容錯移轉的 LLM 設定檔**：Anthropic、OpenAI、相容 OpenAI 的中繼站與免金鑰 Ollama；每個任務可設定多個設定檔並自動容錯移轉。
- **Token 計量**：依任務與工作階段統計用量、快取讀取／寫入，並提供每次呼叫的 LLM 紀錄檢視。
- **MCP 伺服器、Skill、記憶與工作區**：透過遠端工具以及可重複使用的提示詞／作戰手冊擴充 Agent 能力。
- **選用的 Ghidra 靜態分析**：自託管 sidecar 為 Agent 提供 `ghidra_*` 工具，可反編譯函式、擷取字串並排序原生二進位檔的攻擊面；詳見 [`docs/ghidra.md`](docs/ghidra.md)。
- **編譯程式的中繼資料**：`ingest_binary_surface` 可在不需 sidecar 且不執行檔案的情況下，讀取 ELF、PE 與 Mach-O 檔案的架構、強化檢查、匯入項目與內嵌位址；詳見 [`docs/binary-surface.md`](docs/binary-surface.md)。
- **網頁搜尋**：Agent 的搜尋工具支援 Brave、Tavily 或選用的 Keenable 後端，可在 **System → Settings** 設定並將金鑰加密靜態儲存；搜尋也可透過專屬代理伺服器對外連線。
- **單一執行檔**：Next.js UI 透過 `go:embed` 內嵌；PostgreSQL 是唯一的外部相依元件。

---

## 安裝

> 需要 **PostgreSQL**；探索需要 **LLM**（`ANTHROPIC_API_KEY` 或 `OPENAI_API_KEY`，也可於 UI 中設定）。

### 選項 1：一鍵安裝腳本（建議）

```bash
git clone https://github.com/BaaRai/ARTEX.git
cd ARTEX
./install.sh
```

腳本會偵測或安裝 Docker，接著提供 **① all-Docker**（寫入 `.env`、建置面板、Runner 與沙箱映像檔、啟動服務）或 **② 本機建置與執行**（產生 `config.json`、建置內嵌執行檔並啟動）。

開啟 **http://localhost:8787**；`/setup` 會要求輸入啟動時印出的一次性 setup token（`docker compose logs artex | grep "Setup token"`）。

UI 預設監聽 `127.0.0.1`。若要從其他機器存取（或在 WSL 內執行 ARTEX 時從 Windows 存取），請在 `.env` 設定 `ARTEX_BIND_ADDR=0.0.0.0`（setup token 仍會保護首次啟用認領流程），或維持 loopback 並搭配反向代理伺服器或 SSH 通道。

### 選項 2：Docker（Compose checkout 建置或預先建置的 GHCR 映像檔）

從 checkout 使用 Docker Compose 建置：

```bash
git clone https://github.com/BaaRai/ARTEX.git
cd ARTEX
cp .env.example .env            # set POSTGRES_PASSWORD, ARTEX_RUNNER_TOKEN (openssl rand -hex 32), optionally an LLM key
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
# → http://localhost:8787
```

這兩個 build 指令都是必要的：`artex-worker` 與 `artex-egress-proxy` 是 Runner 為每個任務建立實例時所需的 build-only 服務，直接執行 `docker compose up -d --build` 會略過它們（第一個任務就會因 `No such image: artex-egress-proxy:local` 而失敗，見 #900）。

checkout 建置需要 Docker **buildx** 外掛（BuildKit）。Docker Desktop 與 get.docker.com 已內建；發行版套件與 Homebrew 的 docker CLI（Colima）可能未內建。若 `docker buildx version` 失敗，請安裝 `docker-buildx-plugin` 或 `docker-buildx`，或在 macOS 上執行 `brew install docker-buildx`。若缺少它，建置會在第一階段停在 `failed to parse platform`。

發行工作流程會在每個 `v*` 標籤發布多架構映像檔（`linux/amd64`、`linux/arm64`）至 GitHub Container Registry，標籤為 `:latest`、`:v<version>` 與 `:<version>`。`0.7.1` 已發布，下方的 `docker pull` 無須 GHCR 憑證即可執行；發行工作流程會驗證每個發布映像檔皆可匿名拉取，否則將使該工作失敗。

獨立容器需要可從容器連線的既有 PostgreSQL 資料庫，請設定下方的 `ARTEX_PG_*` 變數。範例中使用 Docker Desktop 的 `host.docker.internal` 連線至主機上的 PostgreSQL。在原生 Linux Docker Engine 上，針對主機資料庫請在 `docker run` 加上 `--add-host=host.docker.internal:host-gateway`，或改用資料庫伺服器可連線的主機名稱。

```bash
docker pull ghcr.io/baarai/artex:latest

mkdir -p data keys
docker run -d --name artex \
  --security-opt no-new-privileges:true \
  -p 127.0.0.1:8787:8787 \
  -p 127.0.0.1:8788:8788 \
  -e ARTEX_PG_HOST=host.docker.internal \
  -e ARTEX_PG_PORT=5432 \
  -e ARTEX_PG_USER=artex \
  -e ARTEX_PG_PASSWORD='yourpass' \
  -e ARTEX_PG_DBNAME=artex \
  -e ARTEX_PG_SSLMODE=disable \
  -e ARTEX_JWT_KEY_DIR=/app/keys \
  -v "$PWD/data:/app/data" \
  -v "$PWD/keys:/app/keys" \
  ghcr.io/baarai/artex:latest
# → http://localhost:8787  (docker logs artex | grep "Setup token")
```

在 `docker-compose.yml` 與 `docker-compose.ghcr.yml` 中，`POSTGRES_PASSWORD` 會作為獨立變數傳入 ARTEX。伺服器會將其百分比編碼（percent-encoding）後放入連線 URL，因此密碼可包含 `/`、`?`、`%`、`@`、`:` 或空格。在 `.env` 中，包含 `#` 的值請加上引號，字面上的 `$` 請寫作 `$$`。`ARTEX_PG_*` 變數則直接接收原始密碼；在 shell 中請加上引號。

映像檔內建掃描器工具鏈（`nmap`、`nuclei`、`httpx`、`katana`、`ffuf`、`dalfox`、`sqlmap`、`ripgrep`、`curl`、`npm`⋯⋯）、預先建置的 nuclei 範本（`$NUCLEI_TEMPLATES_DIR=/opt/nuclei-templates`）、隨附的 ffuf 字典檔（`$WORDLISTS_DIR=/opt/wordlists`：`common.txt`、`api.txt`、`subdomains.txt`、`params.txt`——見 `wordlists/README.md`；較大的上游集合可透過 `wordlists/fetch-seclists.sh` 取得）以及內建的 `/app/skills`。下方的 GHCR Compose 檔案會持久化 `./keys` 與 `./data`；它不會掛載主機的 `skills/` 目錄，因此會使用映像檔內建的 skill。

#### 從預先建置映像檔啟動 Compose

`docker-compose.ghcr.yml` 會從已發布映像檔啟動相同的 ARTEX + PostgreSQL 堆疊，無須從 checkout 建置。除非由 `ARTEX_IMAGE_TAG` 覆寫，否則預設固定於 `0.7.2`。首次安裝時請下載該檔案與 `.env.example`：

```bash
curl -fsSLO https://raw.githubusercontent.com/BaaRai/ARTEX/main/docker-compose.ghcr.yml
curl -fsSLO https://raw.githubusercontent.com/BaaRai/ARTEX/main/.env.example
cp .env.example .env            # set POSTGRES_PASSWORD, ARTEX_RUNNER_TOKEN (openssl rand -hex 32)
docker compose -f docker-compose.ghcr.yml --profile build-only pull
# --profile build-only also pulls artex-worker and artex-egress-proxy. The runner
# starts them per task; without them the stack looks healthy but the first task fails.
docker compose -f docker-compose.ghcr.yml up -d
# → http://localhost:8787  (docker compose -f docker-compose.ghcr.yml logs artex | grep "Setup token")
```

在升級映像檔之前，請將目標版本 `docker-compose.ghcr.yml` 的變更合併到你的本機複本中，並保留你的 `.env` 與本機覆寫設定。若要啟用 Landlock，`artex-runner` 環境需要設定 `ARTEX_LANDLOCK: ${ARTEX_LANDLOCK:-enforce}`。單獨拉取映像檔不會更新舊的 Compose 檔案。Runner 的啟動日誌會顯示目前的設定模式。當 Worker 回報降級執行時，[互動式結果](docs/LANDLOCK.md#interactive-sessions)會包含 `landlock_warning`。若要求 Worker 在沒有 Landlock 時必須拒絕執行，請設定 `ARTEX_LANDLOCK=required`。

變更模式會在每個任務的下一道指令執行時替換既有的 Worker。若要立即強制套用，請在升級期間停止並移除受影響的 Worker，否則它們的背景程序與互動式工作階段會繼續沿用舊政策。請參閱 [Landlock 升級步驟](docs/LANDLOCK.md#upgrading)。

```bash
docker compose -f docker-compose.ghcr.yml --profile build-only pull
# --profile build-only also updates artex-worker and artex-egress-proxy, which the
# runner starts per task; a plain pull leaves the old sandbox images in place.
docker compose -f docker-compose.ghcr.yml up -d
```

`ARTEX_IMAGE_TAG` 在 `docker-compose.ghcr.yml` 中預設為 `0.7.2`；請將其設為已發布的標籤（例如 `ARTEX_IMAGE_TAG=0.7.2`）以明確固定版本，或設為 `latest` 以跟隨最新版本。若要使用自訂 skill，請將它們複製到主機目錄，並在 `artex` 的 volumes 加入 `- ./skills:/app/skills`（這會覆蓋內建的 `/app/skills`），同時在 `artex-runner` 的 volumes 加入 `- ./skills:/app/skills:ro`，讓沙箱指令讀取相同的 skill。

#### Windows 與 macOS 上的 Docker Desktop

Docker Desktop 會在 Linux VM 中執行容器，並將專案的 `./data`、`./keys` 與 `./skills` 主機目錄以伺服器無法鎖定權限的 bind mount 方式掛載進容器。Agent 隔離自我測試（fail-closed 降權檢查）因此會拒絕啟動，使 `artex` 容器在啟動時因 `self-test failed ... Bash can create files in /app/data` 而陷入重啟迴圈。啟動時伺服器會以 root 身分執行並對這些路徑做 `chown`/`chmod`，避免 uid-10001 的 Agent 執行器寫入；但在 Docker Desktop 上這無法生效：Windows／WSL 會強制讓 bind mount 變成所有人可寫（`0777`）並忽略 `chown`/`chmod`，而 macOS 則將其呈現為 `fakeowner` 檔案系統，在容器內回報為 `root:root 0755` 卻未實際強制執行，因此 uid 10001 仍可建立檔案。（這也是為什麼 `chmod -R go-w` 在 WSL 有效，但在 Mac 上卻沒有任何作用。）

請在基礎檔案之上疊加 `docker-compose.desktop.yml`，將這三個主機 bind mount 換成由 Docker 管理的具名磁碟區，它們位於 VM 自身的檔案系統中，伺服器的權限強化得以實際生效，因此隔離機制會保持**啟用**（不需加上 `-dev-insecure-no-isolation`）：

如果你正在遷移**既有的 bind mount 部署**，且其 Postgres 資料庫中已存有加密機密資料，請務必在**首次 `up` 之前**將既有的 `keys` 與 `data` 匯入具名磁碟區（或設定 `ARTEX_SECRET_KEY`），否則 ARTEX 在面對存有加密機密但 `keys` 磁碟區為空的資料庫時會拒絕啟動：

```bash
docker compose -f docker-compose.yml -f docker-compose.desktop.yml create artex
docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp ./keys/. artex:/app/keys
docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp ./data/. artex:/app/data
```

接著啟動堆疊：

```bash
# From this checkout — the build-only sandbox images need an explicit build (#900):
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d
# or, from the prebuilt image (use -f docker-compose.ghcr.yml in the migration commands above too):
docker compose -f docker-compose.ghcr.yml -f docker-compose.desktop.yml up -d
```

後續所有 `docker compose` 指令（`logs`、`up -d artex`、`down`、`cp`）請維持相同的 `-f` 參數組合：本機建置使用 `-f docker-compose.yml -f docker-compose.desktop.yml`，執行預先建置的 GHCR 映像檔則使用 `-f docker-compose.ghcr.yml -f docker-compose.desktop.yml`。具名磁碟區在重建後仍會保留，但無法再直接於專案路徑瀏覽 `data` 與 `keys`——請使用 `docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp artex:/app/data ./data` 檢視或備份（`/app/keys` 亦同；使用 GHCR 時請改用 `-f docker-compose.ghcr.yml`）。`/app/skills` 會在磁碟區首次建立時從映像檔內建的 skill 初始化；若有本機 checkout，可用 `docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp ./skills/. artex:/app/skills` 更新；若為沒有 checkout 的純 GHCR 安裝，則可停止服務（`down`）並移除 `skills` 磁碟區，讓下次啟動時從新映像檔重新初始化內建 skill，或是自行 bind mount 存放自訂 skill 的主機目錄。**位於 Linux 檔案系統上的原生 Linux 安裝不需要此覆寫檔**——那裡的主機 bind mount 會強制執行 POSIX 擁有權與權限模式，因此預設的 `docker-compose.yml` 已能通過自我測試，並將 `./data`、`./keys` 與 `./skills` 留在主機上。（注意：WSL2 內的 Docker Engine 若將儲存庫放在 `/mnt/c` 下，會遇到與 Docker Desktop 相同的 `0777` bind mount 限制——請使用此覆寫檔，或將儲存庫搬移到 WSL2 原生的 Linux ext4 檔案系統。）

遠端 MCP 可在系統設定中選擇 `http`（Streamable HTTP）或 `sse`（舊版 SSE）。舊版 SSE 伺服器通常透過 `GET /sse` 建立事件串流，並透過 `/message?sessionId=...` 接收 JSON-RPC；請將 URL 設為 `/sse` 並帶入 `Authorization: Bearer <token>`。

### 選用：Ghidra 靜態二進位分析

選用的 sidecar 會在內建的 `ghidra_*` 工具與 `ghidra` skill 後方掛接 Ghidra 的 `analyzeHeadless`：從執行目錄上傳二進位檔、輪詢分析進度，接著反編譯函式、列出字串並排序攻擊面。二進位檔只會被分析，絕不會被執行。

```bash
docker compose -f docker-compose.yml -f docker-compose.ghidra.yml up -d
```

此選用覆寫檔會在隔離的 `internal: true` Compose 網路上啟動已固定 digest 的 `ghidra-headless-rest` 映像檔（無主機連接埠、無對外流量、`read_only`、`cap_drop: ALL`、`no-new-privileges`、`pids_limit`/`mem_limit`/`cpus`），並將 `artex` 同時接上 `default` 與 `ghidra-internal`（`ARTEX_GHIDRA_URL=http://ghidra:9090`）。未啟用此覆寫檔時不會有任何變更，也不會將這些工具提供給任何 Agent。關於信任邊界、工具清單、資源用量與疑難排解，請參閱 [`docs/ghidra.md`](docs/ghidra.md)。

### 選項 3：預先建置執行檔（Releases）

從 [Releases](https://github.com/BaaRai/ARTEX/releases) 下載對應平台的 zip 壓縮檔。內含 `artex`、`start.sh`（Windows 為 `start.bat`）、`skills/` 與 `config.example.json`：

```bash
cp config.example.json config.json   # fill in the database connection
./start.sh                           # → http://localhost:8787
```

請使用 `start.sh`／`start.bat` 啟動，而非直接執行 `./artex`：它是會在退避後自動重啟程序的常駐腳本。若要在背景執行：`nohup ./start.sh >artex.log 2>&1 &`。

#### 驗證發行版本

每個發行版本都會在 zip 檔案旁附上 `SHA256SUMS` 與 CycloneDX SBOM（`artex-<tag>.cdx.json`，涵蓋 linux/amd64 執行檔中的 Go 模組、前端的 `package-lock.json` 以及 `go.mod`/`go.sum`）。這些 zip 檔案同時附帶 GitHub 建置來源證明（build provenance attestation）。在此機制加入前發布的舊版本則不具備上述項目。

```bash
sha256sum -c SHA256SUMS                           # add --ignore-missing if you downloaded only some zips
gh attestation verify <zip> --repo BaaRai/ARTEX   # built by this repository's release workflow
```

在 Windows 上檢查下載的發行 ZIP 時，請在包含 ZIP 與 `SHA256SUMS` 的目錄中開啟 PowerShell：

```powershell
$zip = 'artex-<version>-windows-amd64.zip' # replace with the exact downloaded asset filename
Get-FileHash -LiteralPath $zip -Algorithm SHA256
Get-Content -LiteralPath 'SHA256SUMS'
```

將 `Hash` 值與 `SHA256SUMS` 中完全相符檔名旁的雜湊值比對（十六進位字母大小寫不影響）。若項目遺失、雜湊不符或來源證明驗證失敗，在查明原因之前請將該封存檔視為未經驗證。

由[發行工作流程](.github/workflows/release.yml)產生的雜湊值與來源證明僅涵蓋其建置出的 ZIP 資產。GitHub 另行產生的原始碼封存檔（例如 `ARTEX-main.zip` 以及發行頁面的「Source code (zip)」與「Source code (tar.gz)」）則不在此列。分支快照會隨分支推進而改變，且即使固定 commit 的封存檔，其壓縮位元組也可能隨時間不同。詳見 [GitHub 的原始碼封存檔說明](https://docs.github.com/en/repositories/working-with-files/using-files/downloading-source-code-archives)。

**若防毒軟體將下載檔案標記為可疑**，請停止使用該檔案、讓已隔離或移除的檔案維持原狀，並保持防毒防護開啟。雜湊比對可核對封存檔與已發布清單是否一致，通過驗證的來源證明則可確認建置來源，但防毒偵測仍需另行評估。在 Windows 上，[防護歷程記錄](https://support.microsoft.com/en-us/windows/security/windows-security/protection-history-in-the-windows-security-app)頁面可檢視警示詳情。若懷疑遭到竄改，請依照 [SECURITY.zh-TW.md](SECURITY.zh-TW.md#回報漏洞) 私下回報，並附上確切的下載 URL、已知的發行標籤或 commit、偵測名稱、時間、防毒軟體與病毒碼版本，以及在不還原檔案的前提下已取得的 SHA-256。回報前請移除敏感資訊。

### 選項 4：從原始碼建置單一執行檔

需要 Node.js >= 20.9（建議使用 Node 22 LTS；前端採用 Next.js 16）與 Go。`./build.sh` 會預先檢查 Node 版本。

```bash
cd web && npm ci && npm run build:static && cd ..
rm -rf server/webui/dist && mkdir -p server/webui && cp -r web/out server/webui/dist
CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex
./start.sh
```

唯有加上 `-tags embedui` 才會將前端內嵌進執行檔。

### 選項 5：跨平台發行封存檔

`build.sh` 預設會建置並內嵌前端、移除除錯資訊，並產出 Linux amd64/arm64、macOS amd64/arm64 與 Windows amd64 的 zip 檔案：

```bash
./build.sh --release
# output: dist/artex-<version>-*.zip

ARTEX_TARGETS=linux/amd64,windows/amd64 ./build.sh --release
./build.sh --target linux/amd64 --upx
```

UPX 預設為停用：自解壓縮執行檔可能與某些核心、虛擬化環境或安全性政策不相容。請僅在確認目標執行環境支援後才加上 `--upx`。

---

## 設定

**資料庫**（`config.json`、`ARTEX_PG_DSN` 或 `ARTEX_PG_*` 環境變數——見[外部 PostgreSQL](#外部-postgresql)）：

```json
{
  "database": {
    "host": "127.0.0.1", "port": 5432,
    "user": "artex", "password": "yourpass",
    "dbname": "artex", "sslmode": "disable"
  }
}
```

**LLM**：`export ANTHROPIC_API_KEY=sk-...`（或 `OPENAI_API_KEY`），也可在 UI 的「LLM Configuration」頁面設定，該頁面也能將本機 Ollama 伺服器新增為免金鑰供應商（格式「Ollama」，預設 Base URL 為 `http://127.0.0.1:11434/v1`）。選用項目：`ARTEX_LLM_PROVIDER`（`anthropic | openai | openai-responses | ollama | bedrock-gateway`）、`ARTEX_LLM_MODEL`、`ARTEX_LLM_BASE_URL`、`ARTEX_LLM_PROXY`。模型清單與連線測試只會存取公開位址；若要測試本機伺服器，請將其精確的 `host:port` 加入 `ARTEX_LLM_PRIVATE_ENDPOINTS`（以逗號分隔，例如 `host.docker.internal:11434`）。若使用自託管模型，請參閱 [docs/local-models.md](docs/local-models.md) 了解決定任務能否透過證明完成的四項關鍵設定。

關於 ARTEX 會儲存哪些資料以及如何移除，請參閱 [LLM 資料保留](docs/llm-data-retention.md)。

**Base URL 常見陷阱**：Anthropic 格式請輸入**不含** `/v1` 的主機網址（例如 `https://api.anthropic.com`）；ARTEX 會自動附加 `/v1/messages`。OpenAI 格式供應商會附加 `/chat/completions`（`openai-responses` 則為 `/responses`），因此其 Base URL **必須**以 `/v1` 結尾（例如 `https://api.openai.com/v1`）。

**Responses 額外參數**：針對 **OpenAI (Responses API)** 設定檔，可在 **Extra arguments (JSON)** 輸入 JSON 物件，為每個請求附加頂層欄位。ARTEX 會拒絕其已自行控制的欄位，包含 `store` 與 `prompt_cache_key`。例如，已核准使用 `gpt-5.6-sol` 的 [Daybreak Blue](https://developers.openai.com/api/docs/guides/daybreak) 專案可填入 `{"access_programs":{"cyber":"daybreak_blue"}}`。請從連結指南中選取模型與 access-program 值；UI 不會從模型名稱推論計畫。使用該設定檔前請先測試連線。

**相容 OpenAI 的閘道器**：任何提供 OpenAI 風格 `/v1/chat/completions` 端點的供應商，都能透過 **OpenAI** 格式運作——不需要專屬格式。請建立格式為 **OpenAI** 的設定檔、將 **Base URL** 設為閘道器的 `/v1` 根路徑、貼上金鑰，接著點擊 *Model* 旁的 **↻** 按鈕載入供應商目錄（`GET /v1/models`）並挑選模型；供應商日後新增的模型會在下次重新整理時出現。例如，`https://api.example.com/v1` 的閘道器會使用其控制台發出的 API 金鑰。

**Bedrock 閘道器**：若閘道器公開了 Bedrock 的 `InvokeModel` 與 `InvokeModelWithResponseStream` 路徑並採用 Bearer Token 驗證，請在 System → LLM 選擇 **Bedrock gateway**。輸入閘道器的 Base URL（例如 `https://gateway.example.com/bedrock`）、完整的 Bedrock 模型 ID，並在 **Bearer token** 填入 Token。若有需要，可在 **Custom gateway headers** 中以每行一個 `Name: Value` 的格式填入靜態標頭。ARTEX 會加上 `/model/{model}/invoke`（或 `/invoke-with-response-stream`）、送出 `anthropic_version: bedrock-2023-05-31`，並解碼 Bedrock 的二進位事件串流。InvokeModel 可能回傳 Anthropic 訊息或 OpenAI 聊天補全（`choices[].message.content`，推理內容位於 `message.reasoning`）；ARTEX 會將聊天補全調整為相同的訊息結構，包含以 `chat.completion.chunk` 幀抵達的情況。若閘道器以 HTTP 400 拒絕 Anthropic 請求內文，ARTEX 會改以 OpenAI 聊天補全內文重試一次，並在後續請求沿用該格式。請手動輸入模型 ID；此閘道器格式不支援取得模型清單操作。Token 與自訂標頭值會在資料庫中加密儲存，並在 UI 中設為僅寫入（write-only）。編輯閘道器 URL 時必須重新輸入 Token，避免儲存的憑證因 URL 更改而被送往其他主機。此格式適用於 Bearer 驗證閘道器；不支援直接使用 SigV4 憑證的 AWS Bedrock。

若以環境變數設定，請設定 `ARTEX_LLM_PROVIDER=bedrock-gateway`、`ARTEX_LLM_BASE_URL`、`ARTEX_LLM_MODEL` 與 `ARTEX_LLM_API_KEY`。選用的 `ARTEX_LLM_CUSTOM_HEADERS` 使用相同的換行分隔 `Name: Value` 格式。

**任務封存儲存**：預設為本機磁碟。設定 `ARTEX_ARCHIVE_STORAGE=s3` 可將冷任務封存套件存放於相容 S3 的貯體（bucket），並在驗證完成後釋放其本機套件空間。既有的本機封存檔仍可繼續使用。關於設定、權限、完整性檢查、暫存磁碟需求與復原方式，請參閱[任務封存儲存](docs/task-archive-storage.md)。

**並行數量**：每個任務的 Worker 數量，於「System Settings」中設定（預設為 3）。

**不可信輸出邊界（預設開啟）**：Worker、Planner、Chat 與主 Agent 的工具結果會以帶有 nonce 標籤的標記框定，讓模型將其視為資料而非指令。未設定或為空時邊界為開啟；設定 `ARTEX_UNTRUSTED_BOUNDARY=0`（或 `false`／`off`／`no`）可停用。額外開銷約為每筆工具結果 154 位元組外加一段系統提示。

**輪詢與失敗迴圈**：若 Worker 重複執行相同的唯讀 Bash 或 WebFetch 呼叫（中間伴隨 sleep）並取得相同回應，系統會暫停等待操作者輸入。相同的保護機制也涵蓋 `ExecuteExtraTool`（每個延遲載入的自訂工具與每個 MCP 工具）與直接的 `mcp__…` 呼叫。簽章由工具名稱與其參數的規範化 JSON 指紋組成，因此鍵順序與空白差異無法隱藏重複呼叫，且被包裝的 Bash 或 WebFetch 呼叫仍保留該工具原有的規則。預設情況下，回應若有改變就會重新計算連續次數，連瀏覽器讀取亦然。自動分類僅使用 `mcp__<server>__<tool>` 的工具名稱部分來辨識等待與寫入操作；額外的 `__` 會讓邊界變得不明確並重置連續次數。寫入操作（例如 `click`、`type`、`fill`、`submit`，或 HTTP `POST`／`PUT`／`PATCH`／`DELETE`）會中斷連續計數。`SearchExtraTools`、`ask_operator`、`record_fact` 與其他平台工具也會持續重置它。預設重複次數為 3 次（`ARTEX_ANTIPOLL_REPEAT`，整數 2–100；未設定或無效時維持 3）。設定 `ARTEX_ANTIPOLL_EXTRA_RESPONSE_HASH=0`（或 `false`／`off`／`no`）可僅依呼叫簽章計算額外工具的讀取次數；否則回應必須相符。`ARTEX_ANTIPOLL_EXTRA_TOOLS` 是以逗號分隔的額外精確工具名稱或以 `*` 結尾的前綴清單（`browser_*`），適用於在 `ExecuteExtraTool` 與 `mcp__…` 之外執行的工具。若要覆寫自動分類，請以逗號分隔列出完整工具名稱。這些清單預設為空、忽略大小寫且不接受萬用字元。直接呼叫與 `ExecuteExtraTool` 內部的工具請使用相同名稱，不需要額外加入 `ARTEX_ANTIPOLL_EXTRA_TOOLS` 項目。

```dotenv
ARTEX_ANTIPOLL_READ_TOOLS=mcp__foo__get_status
ARTEX_ANTIPOLL_WAIT_TOOLS=mcp__foo__wait
ARTEX_ANTIPOLL_MUTATE_TOOLS=mcp__foo__custom_action
```

讀取操作使用一般的回應檢查。等待操作行為如同 `Sleep`：其結果即使是 `OK` 或空字串，也不會取代先前的讀取結果。寫入操作會重置連續次數。若某個名稱同時出現在多個清單中，寫入優先於等待，等待優先於讀取。`Bash`、`WebFetch`、`Sleep` 以及 `record_fact`、`knowledge_lookup` 等保留名稱的固定規則依然適用。

另一個獨立的失敗迴圈機制會在相同呼叫以相同錯誤失敗三次時暫停 Worker（`ARTEX_FAILLOOP_REPEAT`，預設值與範圍相同），且 `ExecuteExtraTool` 或 MCP 的失敗會記在內部工具名稱下。這兩個設定都不會改變 Bash 或 WebFetch 的比對行為。

**雜訊設定檔（預設關閉）**：`ARTEX_NOISE_PROFILE` 用於節制 ARTEX 送往目標的請求（WebFetch、HTTP 自訂工具、豐富化探測）。未設定或 `off` 會保持目前行為：不限速、不快取。`quiet` = 每主機每秒 2 個請求（突發 4、並行 1），`balanced` = 每主機每秒 5 個請求（突發 10、並行 2），`aggressive` = 每主機每秒 20 個請求（突發 40、並行 4）。設定檔會加入抖動（jitter）、在遇 429/503 時退避（遵守 `Retry-After`、有限重試、僅限 GET/HEAD/OPTIONS）、對進行中的相同 GET 進行去重複並短暫快取（60/30/10 秒；絕不快取 POST/PUT/PATCH/DELETE），並每分鐘記錄一行各主機的雜訊摘要。`ARTEX_TARGET_USER_AGENT` 可為未攜帶 User-Agent 的目標請求加上 User-Agent。開啟流量擷取時，使用代理伺服器的 Bash 指令（curl、wget、python-requests）也會依相同速率與抖動逐主機限速，並計入相同的各主機紀錄行。並行上限、重試與快取僅適用於 ARTEX 自身的請求。此為盡力而為（best effort）機制，並非安全邊界。像 nmap 這類原始掃描器不會被限速，繞過代理伺服器的指令（`--noproxy`、移除代理變數）亦然。關閉擷取時，從 Bash 啟動的任何程式都不會被限速。低速緩慢提示區塊在所有情況下都會提供速率旗標。System 設定中的 **Target noise** 卡片可在執行期設定該設定檔（不需重啟）並顯示各主機計數器；一旦儲存，該設定的優先順序會高於 `ARTEX_NOISE_PROFILE`。

**目標退避與無效掃描偵測（開啟流量擷取時預設開啟）**：無論雜訊設定檔為何，若某台主機對經過代理的請求回傳限速回應（429、`Retry-After` 搭配 503、機器人檢查），就會暫停一段時間（依 `Retry-After`，上限 30 秒），接著一次放行一個請求，待回應恢復正常後再回到全速。設定 `ARTEX_TARGET_BACKOFF=off` 可關閉此功能。當 Worker 在某台主機的不同路徑上連續收到 400 次「not found」回應且未發現任何新路由時，其 Bash 結果會提醒此事；達到 1600 次時指令會被停止。發現新路由會重新計數。對每個未知路徑都回傳相同頁面的主機也會被計為「not found」。`ARTEX_NOT_FOUND_STORM` 可調整門檻 400，設為 `off` 則關閉偵測。

**CTF / 實驗室模式（每個任務選用）**：`"task_mode": "ctf"` 或在任務表單選擇 **CTF / lab**，可在你擁有的隔離目標上為單一任務關閉針對正式目標的限速規則。範圍、網路政策、憑證處理與沙箱仍會保留。詳見 [docs/ctf-mode.md](docs/ctf-mode.md)。

**工具提示（開啟流量擷取時預設開啟）**：當 Worker 在 Bash 中手動執行編譯工具能精確完成的操作時，指令結果會指出該工具。若在單一端點上有三個不同請求遭 WAF 拒絕（403/406），會指向 RawHTTP `waf_differential`；對單一變更狀態請求進行平行複製，或對 `/redeem`、`/transfer` 這類路由發出三個變更請求，會指向 RaceHTTP；在單一請求中手動寫出衝突的訊框（`Transfer-Encoding` 與 `Content-Length` 並存，或任一出現兩次），會指向 RawHTTP `desync_probe`。每個意圖只會提示一次（WAF 則為每個端點一次），且絕不會停止指令。設定 `ARTEX_BASH_PREEMPT_REPEAT=off` 可連同迴圈偵測一併關閉這些提示。

**DNS 豐富化對外流量（獨立邊界）**：非同步豐富化引擎會直接查詢 DNS，不會經過錄製代理伺服器，因此設定的 HTTP 代理既不會承載也不會隱藏這些查詢。`ARTEX_DNS_RESOLVERS` 用來選擇解析器：未設定時使用部署環境的 `/etc/resolv.conf`，`off` 停用 DNS 豐富化，而以逗號分隔的 `IP`、`IP:port` 或 `host:port` 清單則會將其限制於這些解析器。若沒有可用的解析器，豐富化會保持停用，而不會退回公開解析器。

**掃描器 User-Agent（每個任務選用）**會為支援的目標請求加上穩定的 ARTEX User-Agent，讓防禦方能將其關聯到已核准的評估作業。詳見[設定與 WAF 分流指南](docs/scanner-user-agent.md)。

**低速緩慢 Agent 導引（預設關閉）**：當設定雜訊設定檔時，Planner、Worker、主 Agent 與聊天 Agent 會收到由程式控管的提示區塊，內含設定檔的各主機限制與已安裝掃描器的確切速率／延遲旗標，指示它們一次測試一台主機、遇 429/503 退避，且絕不為了趕期限而提高速率。

**執行預算（預設關閉）**：`ARTEX_TASK_BUDGET_TOKENS`／`ARTEX_TASK_BUDGET_TURNS` 限制整個任務的總花費（Planner 回合與 Worker）；`ARTEX_INTENT_BUDGET_TOKENS`／`ARTEX_INTENT_BUDGET_TURNS` 限制單次 Worker 執行。未設定或為 `0` 代表無上限。當剩餘任務預算無法支應預估成本（已完成 Worker 的平均值，否則為 50,000 tokens 與 10 回合）時，不會啟動 Worker。接近收尾保留額度（5% 與 20,000 tokens 取較大者，以及 2 回合）時，任務會進入強制收尾：Planner 撰寫摘要與最終目標判定，Worker 僅能寫回結果。若目標達成則任務以 `done` 結束，否則為 `timeout`。常規 Planner 回合僅在剩餘預算足以支應 Planner 預估與下一個 Worker 時才會啟動；一旦花費超過任務預算加上保留額度，會略過最終 Planner 回合，任務在不進行最終目標判定的情況下結算（`timeout`）。實務下限：低於 50,000 tokens 不會啟動任何 Worker；50,000–70,000 通常只夠一個 Worker 並隨即收尾；若要真正展開探索，請設定遠高於 70,000 的值。建立帳本時（包含重啟後與重新喚醒並丟棄舊帳本後），`llm_usage` 中 Planner、Worker、Judge 與 Compactor 的資料列都會計回上限。已位於收尾保留額度內的已還原任務不會再獲得另一個 Worker：僅剩下該保留額度，執行會直接收尾。來自 Agent 工具的自動重新喚醒（`set_goals`、`add_intent`）會拒絕已逾時、結算中與預算耗盡的任務；只要沒有任何執行預算耗盡，操作者仍可從控制台或聊天恢復執行。聊天、目標拆解與額外提問雖然儲存在同一任務中，但不計入此預算。各 Worker 的平均值不會在重啟後還原（用量資料列沒有執行邊界），因此在本程序中有 Worker 完成之前，預估都會從預設值重新開始。

**世界模型 sidecar（預設關閉）**：`ARTEX_JEPA_MODE`（`off | shadow | active`）讓面板可要求選用的 `artex-jepa` sidecar，根據不含機密資訊的結構化描述來替任務錄製代理所擷取的流量評分。它絕不會擴大範圍，也不會禁止任何請求；緩慢或失效的 sidecar 絕不會阻塞任務。此模型從未訓練狀態開始：請先透過 `ARTEX_JEPA_RECORD=true` 記錄狀態轉移並訓練，或下載已發布的檢查點（checkpoint）。請搭配 `docker-compose.jepa.yml` 覆寫檔（或 Helm 的 `jepa.enabled`）啟動；詳見 [docs/jepa.md](docs/jepa.md)。

**常用旗標**：`./start.sh -addr :8787 -proxy :8788`（`-addr` 為前端／API，`-proxy` 為流量錄製代理伺服器）。

### 外部 PostgreSQL

ARTEX 已支援外部 PostgreSQL 16+ 執行個體——`docker-compose.yml` 中的 `postgres` 服務只是隨附的預設選項。由於資料庫屬於啟動設定且是系統的單一真相來源，UI 中沒有執行期的資料庫切換器：請更改環境變數並重啟伺服器以指向另一個執行個體。

可透過完整連線字串或個別組件來設定連線：

- **`ARTEX_PG_DSN`**：完整的 PostgreSQL 連線 URL（例如 `postgres://artex:pass@db.example.internal:5432/artex?sslmode=require`）。設定後會優先於 `ARTEX_PG_*` 變數，且你須自行將使用者名稱或密碼中的 URL 特殊字元做百分比編碼。
- **`ARTEX_PG_*` 個別組件**（建議在密碼包含 `/`、`?`、`%`、`@`、`:` 或空格時使用——ARTEX 會自動將使用者名稱與密碼做百分比編碼，並在啟動時將 `ARTEX_PG_PASSWORD` 從環境變數移除）：
  - `ARTEX_PG_HOST` — PostgreSQL 主機
  - `ARTEX_PG_PORT` — PostgreSQL 連接埠（預設 `5432`）
  - `ARTEX_PG_USER` — 資料庫使用者
  - `ARTEX_PG_PASSWORD` — 資料庫密碼（原始值，未經 URL 編碼）
  - `ARTEX_PG_DBNAME` — 資料庫名稱
  - `ARTEX_PG_SSLMODE` — TLS 模式（`disable`、`require`、`verify-ca`、`verify-full`）

#### 不使用隨附 `postgres` 服務的 Compose

若要搭配 Docker Compose 連線外部 PostgreSQL 伺服器，請從 `docker-compose.yml` 移除 `postgres` 服務、`depends_on` 區塊與 `pgdata` 磁碟區，並將 `artex` 指向你的資料庫：

```yaml
services:
  artex:
    image: ghcr.io/baarai/artex:latest
    security_opt:
      - "no-new-privileges:true"
    environment:
      # Option A: individual parts (recommended; percent-encodes special characters)
      ARTEX_PG_HOST: ${ARTEX_PG_HOST:?Set ARTEX_PG_HOST in .env}
      ARTEX_PG_PORT: ${ARTEX_PG_PORT:-5432}
      ARTEX_PG_USER: ${ARTEX_PG_USER:-artex}
      ARTEX_PG_PASSWORD: ${ARTEX_PG_PASSWORD:?Set ARTEX_PG_PASSWORD in .env}
      ARTEX_PG_DBNAME: ${ARTEX_PG_DBNAME:-artex}
      ARTEX_PG_SSLMODE: ${ARTEX_PG_SSLMODE:-require}
      # Option B: full DSN (overrides ARTEX_PG_* when set)
      # ARTEX_PG_DSN: ${ARTEX_PG_DSN}
      ARTEX_JWT_KEY_DIR: /app/keys
    ports:
      - "${ARTEX_BIND_ADDR:-127.0.0.1}:8787:8787"
      - "127.0.0.1:8788:8788"
    volumes:
      - ./data:/app/data
      - ./keys:/app/keys
    restart: unless-stopped
```

#### 本機磁碟用量（`data/`）

將 PostgreSQL 移到外部主機**不會**將執行期的 `data/` 目錄移出本機磁碟。`data/` 仍會儲存溢出的 HTTP/TCP 流量二進位區塊（`data/traffic/_blobs`）、LLM 紀錄、任務工作檔案與本機任務封存檔，因此若 `data/` 位於容量較小的磁碟區上，高負載工作仍可能塞滿主機磁碟。請將 `data/` 掛載到足夠大的磁碟區，並考慮設定 `ARTEX_ARCHIVE_STORAGE=s3`（詳見[任務封存儲存](docs/task-archive-storage.md)），將冷任務封存檔卸載至物件儲存。

### 反向代理伺服器部署（HTTPS／僅對外暴露 443）

前端、API 與 SSE 串流共用連接埠 8787（執行檔預設監聽 `127.0.0.1:8787`；Docker 容器發布於 `127.0.0.1`），且活動串流預設為同源（same-origin），因此**不需要 `NEXT_PUBLIC_SSE_BASE`**：只需對外開放 443 並將 8787 留在內部即可。

SSE 會維持長連線並持續推送資料，因此代理伺服器**必須停用緩衝（buffering）**；否則瀏覽器雖然能連線，卻永遠收不到事件。

先將明文 HTTP 重新導向，確保書籤中的 `http://` URL 永遠不會未經加密就抵達應用程式：

```nginx
server {
    listen 80;
    server_name your.domain.com;
    return 301 https://$host$request_uri;
}
```

接著設定 TLS 伺服器：

```nginx
server {
    listen 443 ssl;
    server_name your.domain.com;
    # ssl_certificate / ssl_certificate_key ...

    location / {
        # 512 MiB combined file limit plus 1 MiB of multipart metadata.
        client_max_body_size 513m;
        proxy_request_buffering off;

        proxy_pass http://127.0.0.1:8787;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;

        # SSE essentials: buffering off, long timeouts, HTTP/1.1
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
    }
}
```

**代理伺服器後方的登入速率限制**：登入允許每個用戶端 IP 每分鐘嘗試 10 次。在代理伺服器後方，所有請求都來自代理伺服器的位址，因此若未額外設定，所有使用者會共用同一個
額度，只要有一名攻擊者失敗 10 次登入，就會把包含管理員在內的所有人鎖住長達 15 分鐘。請保留 `X-Forwarded-For` 標頭，並將 `ARTEX_TRUSTED_PROXIES`（以逗號分隔的 CIDR，預設為空）設為 ARTEX 所見代理伺服器的連線來源位址：

- **nginx 與 ARTEX 都在主機上**（執行檔、`./start.sh`）：對端位址為 `127.0.0.1`；請以 `ARTEX_TRUSTED_PROXIES=127.0.0.1/32` 啟動 ARTEX。
- **nginx 在主機上，ARTEX 在 Docker 中**（`docker-compose.yml`）：連線來自 Docker bridge 閘道器（`172.x` 位址），而非 `127.0.0.1`。請透過 `docker network inspect artex_default --format '{{(index .IPAM.Config 0).Gateway}}'`（網路名稱為 `<專案目錄>_default`）查詢，在 `.env` 放入 `ARTEX_TRUSTED_PROXIES=<gateway>/32`，再執行 `docker compose up -d`。

對於該清單內的對端，ARTEX 會從右側開始讀取 `X-Forwarded-For`，取第一個非受信任代理伺服器的位址；來自其他對端的該標頭會被忽略。請僅信任由你維運的代理伺服器：受信任的對端可以宣稱任何用戶端位址。

**安全性標頭**：每個回應皆會攜帶 `X-Content-Type-Options: nosniff`、同源 referrer 政策與 `frame-ancestors 'self'` CSP；控制台文件另會附加 `Permissions-Policy` 與 COOP/CORP。唯有確認請求為 HTTPS（直接透過 TLS，或來自受信任代理伺服器的 `X-Forwarded-Proto: https`）時，才會傳送 `Strict-Transport-Security`。上述同一份清單也會啟用此功能，因此當前端掛載 nginx 時，設定 `ARTEX_TRUSTED_PROXIES` 後 443 伺服器就會回應 HSTS。

**嵌入控制台**：將 `ARTEX_FRAME_ANCESTORS` 設為以逗號分隔的 HTTPS 父層來源（origin）清單（例如 `https://console.example.com`），即可讓控制平面在 iframe 中顯示控制台。清單非空時，CSP 的 `frame-ancestors` 會填入這些來源，並省略 `X-Frame-Options`。留空（預設值）則維持 `frame-ancestors 'self'` 與 `X-Frame-Options: SAMEORIGIN`。請僅列出你控制的來源：其中任一來源上的頁面都能以已登入操作者的工作階段嵌入控制台。系統不接受純 HTTP（CSP 也會比對其 HTTPS 升級版本）。

> 唯有在 SSE 需要使用與頁面不同的來源（例如專屬子網域）時，才需要在**建置期**設定 `NEXT_PUBLIC_SSE_BASE`（它會在 `next build` 期間嵌入靜態套件中；在容器執行期設定沒有任何效果）。

---

## 維運

### 排查空的工具呼叫

在任務的工作階段紀錄中，展開受影響的工具呼叫並比較 **Command** 與 **Output**。`UNTRUSTED_OUTPUT` 標記用來標示工具輸出的邊界；這些屬於預期行為，排查期間應保持開啟。

- **Command 顯示 `{}`。** 記錄到的工具輸入是空的 JSON 物件。對於需要指令參數的工具而言，這代表缺少指令參數。請檢查產生該呼叫的模型與版本。
- **Command 顯示 `(empty)` 或 `(failed to load)`。** 紀錄中沒有可供顯示的輸入細節，或無法載入。若工作階段紀錄內含有指令，請在回報時一併指出此落差。
- **Output 顯示 `[]`。** 這是記錄到的結果內文。在對實際執行內容下結論之前，請分別檢查該列的成功／失敗指示器與輸入內容。

若問題反覆出現，請提供 ARTEX 版本或 commit、模型與版本，以及受影響輸入與結果的去敏摘錄。分享前請移除憑證、目標資料與其他敏感內容。

### 檢視已發布的安全漏洞公告

關於 CVE 與 GHSA 的檢視工作流程，請參閱[檢視已發布的安全漏洞公告](docs/operator-advisory-review.md)。

### 備份

`scripts/backup.sh` 會以時間戳記輸出並輪替備份 Postgres 資料庫（以及選用的資料目錄）：

```bash
scripts/backup.sh --with-data          # db dump + host data/ archive, keep 14
scripts/backup.sh --keep 7             # db only, keep 7
```

> **使用 `docker-compose.desktop.yml`（具名磁碟區）時：** `--with-data` 會封存主機上的 `./data` 目錄，而非 Docker 管理的 `data` 磁碟區。請直接透過 `docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp artex:/app/data ./data`（GHCR 請改用 `-f docker-compose.ghcr.yml -f docker-compose.desktop.yml`）備份具名磁碟區，或透過 `docker run --rm -v <project>_data:/from:ro -v "$PWD/backups":/to alpine tar -czf /to/artex-data.tar.gz -C /from .` 封存（`<project>_data` 為 Compose 專案的 `data` 磁碟區——可用 `docker compose -f docker-compose.yml -f docker-compose.desktop.yml config --volumes` 與 `docker volume ls` 查詢磁碟區名稱；專案的 `keys` 磁碟區也請以同樣方式備份）。

在 `postgres` 服務執行中且目標資料庫為空的情況下，還原傾印檔：

```bash
gunzip -c backups/artex-db-<timestamp>.sql.gz | docker compose exec -T postgres \
  sh -c 'exec psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

儲存的機密資料（LLM API 金鑰、代理伺服器與閘道器自訂標頭、MCP 環境變數、任務憑證、通知管道設定、聊天機器人 Token、Brave／Tavily 搜尋金鑰、網頁搜尋與全域代理伺服器、自訂工具的執行規格、擷取代理重寫規則）皆以 `keys/secret.key`（首次啟動時產生，權限 0600，位於 `jwt.key` 旁）加密存放於資料庫中。**缺少該金鑰的資料庫備份無法還原這些機密資料**：請將 `keys/` 與傾印檔分開但一併備份。沒有持久化磁碟的部署請設定 `ARTEX_SECRET_KEY`（32 位元組，base64 或 hex，例如 `openssl rand -base64 32`）。當資料庫存有加密機密卻沒有可用金鑰時，ARTEX 會拒絕啟動。

每日排程 cron 範例（03:20，操作者 crontab）：

```
20 3 * * * cd /path/to/ARTEX && scripts/backup.sh --with-data >> backups/backup.log 2>&1
```

### 更新與升級

> 升級僅會替換程式，絕不會動到資料：Postgres 磁碟區 `pgdata`、`./data`（流量索引、任務檔案、紀錄）、`./keys`（`jwt.key`、`secret.key`）與 `./skills` 都會完整保留。**不需要任何手動資料庫步驟**：每次啟動時，ARTEX 都會套用內嵌的 `schema.sql` 基準，再依相依順序執行[待處理的遷移](docs/ARCHITECTURE.md#database-migrations)，每項遷移皆在獨立交易中執行。重新啟動新的執行檔即完成升級。升級前請先備份 `./data`、`keys/` 與資料庫。

> **在 [Docker Desktop 覆寫檔](#windows-與-macos-上的-docker-desktop)（Windows／macOS）上**，`data`、`keys` 與 `skills` 是具名磁碟區而非主機目錄。`data` 與 `keys` 會如常跨升級保留，但 `skills` 磁碟區只會在首次建立時從映像檔初始化，因此較新映像檔更新的內建 skill 不會自動寫入既有的磁碟區。升級後，你可以從本機 checkout 以 `docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp ./skills/. artex:/app/skills` 重新整理；若是沒有 checkout 的 GHCR 安裝，請先停止服務（`docker compose -f docker-compose.ghcr.yml -f docker-compose.desktop.yml down`，本機建置則用 `-f docker-compose.yml`）並移除該磁碟區（`docker volume rm <project>_skills`，透過 `docker compose ... config --volumes`／`docker volume ls` 確認專案的磁碟區名稱），讓下次啟動時從新映像檔重新初始化內建 skill（或者改以 bind mount 掛載存放自訂 skill 的主機目錄）。

**更新橫幅（選用，預設關閉）**：以 `ARTEX_UPDATE_CHECK=1` 啟動 ARTEX，系統會向公開的 GitHub releases API 查詢最新標籤，每 24 小時最多查詢一次（快取於記憶體中；失敗的檢查不會在該時間窗內重試）。有更新版本時，Web UI 會顯示可關閉的橫幅並連結至 Releases。此請求僅會傳送 `User-Agent: artex-update-check`。未設定時，ARTEX 不會發出任何更新請求，也不會顯示橫幅。

#### 從 2026-10-23 之前複製的儲存庫升級

當天儲存庫的歷史紀錄曾經重寫，以從 commit 中繼資料移除個人電子郵件地址。早於該時間點複製的儲存庫無法 fast-forward，`./update.sh` 現在會直接停止，而非靜默重建舊程式碼。只需復原一次，之後即可正常升級：

```bash
git stash                 # only if you have local changes
git fetch origin
git reset --hard origin/main
git stash pop             # only if you stashed
```

你的資料不會受到影響：`./data`、`pgdata` 磁碟區與 `./skills` 都不在 git 歷史紀錄中。

#### 選項 1：一鍵更新腳本

```bash
cd ARTEX
./update.sh
```

腳本可選用執行 `git pull`，接著提供 **① Docker 更新**（重建面板、Runner 與沙箱映像檔，然後重建 `artex` 與 `artex-runner`）或 **② 本機建置更新**（重建前端靜態資產，再重新編譯 `./artex`；請重新啟動程序以生效）。

#### 選項 2：Docker（Compose 或 GHCR 映像檔）

```bash
cd ARTEX
git pull
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d artex artex-runner
docker image prune -f            # optional
```

`--profile build-only` 建置會讓各任務的沙箱映像檔與 checkout 保持同步，與 `./update.sh` 相同；若缺少它，拉取了修改 `Dockerfile.worker` 或 `Dockerfile.egress-proxy` 的更新後，執行中的堆疊仍會留在舊映像檔（#900）。

若直接執行預先建置的 `ghcr.io/baarai/artex` 容器，請拉取新標籤（`docker pull ghcr.io/baarai/artex:latest` 或固定的 `:v<version>`），並以相同的 `/app/data` 與 `/app/keys` 掛載重建容器。若執行預先建置的 Compose 堆疊，更新方式為：

```bash
docker compose -f docker-compose.ghcr.yml --profile build-only pull
docker compose -f docker-compose.ghcr.yml up -d
```

#### 選項 3：預先建置執行檔

下載新的 zip、停止舊程序、覆寫 `artex` 與 `skills/`（保留 `config.json` 與 `data/`），然後重新啟動：

```bash
cp -r <extracted dir>/skills ./ && cp <extracted dir>/artex ./
./start.sh
```

#### 選項 4：從原始碼建置

```bash
git pull
cd web && npm ci && npm run build:static && cd ..
rm -rf server/webui/dist && mkdir -p server/webui && cp -r web/out server/webui/dist
CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex
# restart ./start.sh
```

---

## 開發

```bash
./dev.sh    # backend(:8787) + traffic proxy(:8788) + frontend next dev(:5173) → http://localhost:5173
```

- 後端：`go run ./cmd/artex`（未加上 `-tags embedui` 時不會內嵌前端）
- 前端：`cd web && npm run dev`（`/api` 會反向代理至後端，支援熱重載）
- 測試：`go test ./...`
- 在本機重現快速 CI 檢查：`./scripts/verify.sh`（加上 `--full` 可執行 `-race` 與靜態網頁建置；加上 `--security` 可執行 `govulncheck`）
- 安全性掃描：安裝 `govulncheck` 並執行 `./scripts/verify.sh --security`（CI 會在每次 push 與 pull request 執行此檢查）
- 模擬預覽（無後端）：`cd web && NEXT_PUBLIC_MOCK=1 npm run dev`

---

## 架構

ARTEX 是一個由 **LLM 多 Agent 驅動的自動化滲透測試系統**：Go 單體後端（內嵌 Next.js UI）+ PostgreSQL。Agent 能力來自 [`norma`](https://github.com/Autumn-27/norma) SDK（`agentcore`／`tool`／`permission`／`harness`／`memory`／`transcript`）。其核心為**雙圖譜架構**，並搭配兩項自主機制：**Worker 之間的程序級資訊交換**，以及 **Planner 的多輪共用待辦清單**。

```mermaid
flowchart TB
  subgraph FE["Frontend Next.js (go:embed embedded single binary)"]
    UI["Dashboard · Tasks · Assets · Coverage graph · Traffic · Workspace · System settings"]
  end
  subgraph SRV["server (Go net/http)"]
    API["REST /api/*  JWT auth  SSE"]
    ENG["engine scheduling loop"]
    MGR["Manager  task/engine/store lifecycle"]
  end
  subgraph AG["agent (norma SDK)"]
    GO["goals  goal decomposition + scope extraction"]
    PL["planner  the planner (sole intent generator)"]
    WK["worker  executor ×N"]
    MA["mainagent  human-in-the-loop"]
  end
  subgraph DB["PostgreSQL"]
    AGRAPH["Asset graph  assets / companies / task_scope"]
    EGRAPH["Exploration graph  exploration_nodes / anchors / activity"]
  end
  subgraph SUB["Supporting subsystems"]
    PROXY["Traffic recording proxy  MITM + CA tracing"]
    GUARD["guard / intercept  tool approval gate"]
    ENR["enrich  DNS / HTTP async enrichment"]
    EXT["MCP · skills · memory · report"]
  end

  UI -->|HTTP| API
  API --> MGR --> ENG
  ENG --> PL
  ENG --> WK
  API --> MA
  API --> GO
  PL --> DB
  WK --> DB
  MA --> DB
  GO --> DB
  WK -->|"Bash / HTTP fully traced"| PROXY
  WK --> GUARD
  WK --> ENR
  PL -.-> EXT
  WK -.-> EXT
  MA -.-> EXT
```

| 層級 | 職責 |
| --- | --- |
| **Frontend** | 透過 `go:embed` 內嵌的 Next.js 靜態匯出；任務、資產、探索與覆蓋率圖譜、流量、人機協作聊天 |
| **server** | `net/http` 路由、JWT 驗證、SSE；`Manager` 管理任務、引擎與資料庫 store |
| **engine** | 每個任務一個 `plannerLoop` + N 個 Worker goroutine；意圖認領、逾時／暫停／排空（drain） |
| **agent** | goals／planner／worker／mainagent；`ToolSet` 將雙圖譜暴露為 LLM 工具 |
| **db** | PostgreSQL 持久化（pgx）；啟動時套用內嵌 schema 與遷移 |
| **Supporting** | 錄製型 MITM 代理伺服器、核准閘門、非同步豐富化、MCP／skill／記憶／報告 |

關於程式碼層級的地圖（執行流程、信任邊界、設計決策），請參閱 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)；關於啟動流程、設定優先順序、備份與金鑰輪替，請參閱 [docs/OPS.md](docs/OPS.md)。

---

## 安全性

請透過 GitHub Security Advisories 私下回報漏洞；詳見 [SECURITY.zh-TW.md](SECURITY.zh-TW.md)。

維運安全性特性：

- **靜態機密加密**：LLM 金鑰／代理伺服器／閘道器標頭、MCP 環境變數、任務憑證、通知設定、聊天機器人 Token、搜尋金鑰、代理伺服器、自訂工具執行規格、擷取代理重寫規則與流量證據快照，皆以 `keys/secret.key`（或 `ARTEX_SECRET_KEY`）透過 AES-256-GCM 加密。當存在加密資料卻沒有可用金鑰時，ARTEX 會拒絕啟動。
- **首次啟用認領**：`/setup` 需要啟動時印出的一次性 Token；UI 預設綁定至 `127.0.0.1`。
- **登入防護**：每個用戶端 IP 每分鐘限嘗試 10 次，並可透過 `ARTEX_TRUSTED_PROXIES` 在反向代理伺服器後方正確歸屬用戶端位址。
- **不可信工具輸出**：預設會為每個 Agent 將輸出框定為資料（提示詞注入邊界）。
- **發行完整性**：發行封存檔附有 SHA-256 雜湊、CycloneDX SBOM 與 GitHub 建置來源證明。

---

## 關於本專案

本儲存庫為原本由 [Autumn-27](https://github.com/Autumn-27) 所建立之 ARTEX 的活躍維護社群延續版本。它在相同的 AGPL-3.0 授權條款下，以自有功能與修復獨立發展，變更紀錄見 [CHANGELOG.md](CHANGELOG.md)。原儲存庫已不再公開，因此連結指向作者個人頁面。

---

## 參考與致謝

- [Cairn](https://github.com/oritera/Cairn)
- 核准詳情 UI 靈感源自 [AegisHook](https://github.com/RuoJi6/AegisHook)

---

## 授權與免責聲明

### 開源授權

本專案依據 **GNU Affero General Public License v3.0 (AGPL-3.0)** 授權；完整條款請見 [LICENSE](LICENSE) 檔案。

任何人皆可使用、修改與散佈本專案，但**衍生作品也必須依 AGPL-3.0 開源**；特別是**如果你修改本專案並透過網路提供給使用者（例如作為線上服務），你必須將對應的完整原始碼提供給這些使用者**。

> **重要**：開源授權不會限制軟體的使用方式。下方的使用限制與免責聲明為維護者附加的額外條款。

**ARTEX 是一款攻擊性安全工具。請僅針對你擁有的系統，或經明確授權測試的目標（你自己的實驗室、所屬組織的資產，或符合漏洞獎勵／漏洞揭露計畫公開範圍與交戰規則的目標）使用。任何未經授權的使用均違反這些條款。**

### 允許使用

- 閱讀、學習與研究本專案原始碼；
- 在你擁有的系統或隔離實驗室環境中執行；
- 在已授權的漏洞獎勵／漏洞揭露目標上，於公開範圍與交戰規則內執行；
- 學術研究與程式碼審查。

### 禁止行為

- 未經擁有者明確授權，掃描、探測、利用或攻擊任何網站、線上服務或連網系統；
- 超出計畫公開範圍或違反交戰規則進行測試；
- 非法入侵、資料竊取、勒索、阻斷服務或任何破壞性或犯罪活動；
- 任何違反你所在國家或地區法律法規的行為。

### 合規責任

使用者必須遵守所在國家或地區關於網路安全、資料保護與電腦犯罪的所有法律法規。**因使用本工具而產生的一切法律責任與後果，概由使用者自行承擔。**

### 免責聲明

本專案按「現狀」提供，不附帶任何明示或默示擔保。作者與貢獻者對因使用本工具（無論是否依規定使用）而造成的任何直接或間接損失、資料遺失、系統損壞或法律糾紛概不負責。**下載、安裝或使用本專案即代表你已閱讀、理解並同意上述所有條款。**

## 容器沙箱（預設 `ARTEX_SANDBOX=required`）

> **重大變更：** `ARTEX_SANDBOX` 預設為 `required`。Agent 指令（`Bash`、shell、自訂指令／腳本工具）會透過 `artex-runner` 在每個任務獨立、用完即棄的 `artex-worker` 容器內執行，而非直接執行於面板容器。若 `artex-runner` 無法使用，ARTEX 會拒絕啟動任務並暫停執行中的任務，且不會退回本機執行。若要在開發時明確關閉，請設定 `ARTEX_SANDBOX=off`（啟動時會印出醒目警告橫幅，並在每個任務的事件日誌寫入 `sandbox=off`）。

Runner、Worker 與代理伺服器服務皆包含在 `docker-compose.yml` 與 GHCR Compose 檔案中。`install.sh` 與 `update.sh` 會產生 `ARTEX_RUNNER_TOKEN` 並建置這三個映像檔：

```bash
./install.sh          # first install
./update.sh           # existing checkout
```

從原始碼 checkout 手動執行：

```bash
# Set ARTEX_RUNNER_TOKEN in .env once: paste after ARTEX_RUNNER_TOKEN= what the
# next command prints. Compose runs no command it finds in .env.
openssl rand -hex 32
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
```

在 `.env` 中寫成 `ARTEX_RUNNER_TOKEN=$(openssl rand -hex 32)` 會直接把這些字元本身當作 Token，導致每一份安裝的 Token 都完全相同。面板與 `artex-runner` 會拒絕使用包含 `$(` 或 `${` 的 Token 啟動。

從已發布映像檔啟動：

```bash
# ARTEX_RUNNER_TOKEN must be set in .env.
docker compose -f docker-compose.ghcr.yml --profile build-only pull
docker compose -f docker-compose.ghcr.yml up -d
```

`docker-compose.sandbox.yml` 仍保留作為既有指令的相容性覆寫檔，但已不再必要。

關於 Runner API、各任務獨立內部網路、HTTP/SOCKS5 egress 允許清單代理伺服器以及安全性邊界，請參閱 [`docs/SANDBOX.md`](docs/SANDBOX.md)。
