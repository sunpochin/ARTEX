# 安裝 ARTEX

[English](INSTALL.md) · [Bahasa Indonesia](INSTALL.id.md) · [Deutsch](INSTALL.de.md) · [日本語](INSTALL.ja.md) · [Русский](INSTALL.ru.md) · [繁體中文（台灣）](INSTALL.zh-TW.md)

> 本文件為 [INSTALL.md](INSTALL.md) 的繁體中文（台灣）翻譯。如內容有差異，以英文版為官方基準。

ARTEX 為自託管平台，支援的安裝方式是透過 Docker Compose 一併啟動 ARTEX 與 PostgreSQL。進行探索需要 LLM API 金鑰，但控制台在沒有金鑰的情況下也能啟動，之後再於 UI 中新增即可。

| 方式 | 需求 | 適用情境 |
| --- | --- | --- |
| 一鍵腳本 | 含 Compose v2 的 Docker，或 Go 1.26 與 Node 22 | 想由腳本自動選擇 Docker 或本機建置 |
| Docker Compose | Docker Engine 28+ 或 Docker Desktop、Compose v2、buildx | 想檢視並掌控每個步驟 |
| 預先建置執行檔或原始碼建置 | Go 1.26、Node 22、既有的 PostgreSQL、在 Linux 上以 root 啟動 | 無法執行 Docker，或想要單一執行檔 |

## 系統需求

- 含 Compose v2 與 buildx 外掛的 Docker Engine；Docker Desktop 已內建兩者。缺少 buildx 時，從 checkout 建置會停在 `failed to parse platform`。
- 當 rootless Podman 的 API socket 可透過 Unix socket 連線時，也可作為容器引擎使用。Runner 在容器內一律連線至 `/var/run/docker.sock`，而 Compose 會從 `ARTEX_DOCKER_SOCK` 掛載主機端；`install.sh` 與 `update.sh` 會自動解析 rootless Podman socket（`podman info`）、驗證後寫入 `.env`。若使用其他引擎路徑，請自行設定 `ARTEX_DOCKER_SOCK`。rootless Podman 底下的任務網路、cgroup 限制、連接埠發佈與工作區擁有權目前尚未經過驗證（#799；#742 的後續追蹤），因此腳本仍會顯示警告而非宣稱完全支援。
- Compose 檔案會自動啟動 PostgreSQL 16。本機執行檔或獨立容器則需要既有的資料庫。
- 探索需要相容於 Anthropic 或 OpenAI 的 API 金鑰，可設定於 `.env`，或稍後於 **System, LLM** 中新增。
- 主機上的連接埠 8787（控制台）與 8788（錄製代理伺服器）未被佔用。

## 選項 1：一鍵腳本（建議）

```bash
git clone https://github.com/BaaRai/ARTEX.git
cd ARTEX
./install.sh
```

選擇 **1) all-Docker**。腳本會建立 `.env`、啟動服務並印出網址。它也能在支援的 Linux 發行版上安裝 Docker。

開啟 <http://localhost:8787>。首次造訪時，`/setup` 會要求輸入啟動時印出的一次性 setup token：

```bash
docker compose logs artex | grep "Setup token"
```

## 選項 2：手動執行 Docker Compose

```bash
git clone https://github.com/BaaRai/ARTEX.git
cd ARTEX
[ -f .env ] || cp .env.example .env   # set POSTGRES_PASSWORD, optionally an LLM key
# set ARTEX_RUNNER_TOKEN too: Compose refuses to start while it is empty
# (openssl rand -hex 32)
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
docker compose logs artex | grep "Setup token"
```

`.env.example` 中的 `ARTEX_RUNNER_TOKEN` 是刻意留空的：它是面板與 Runner 共用的機密值，因此每份安裝都必須使用自己的值。請在執行第一個 `docker compose` 指令前，將 `openssl rand -hex 32` 的輸出貼在 `ARTEX_RUNNER_TOKEN=` 後方。在可能缺少 `cp` 與 `openssl` 的 PowerShell 環境中，對應的兩個步驟如下：

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }   # keeps an existing .env
$b = New-Object byte[] 32
[System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b)
-join ($b | ForEach-Object { $_.ToString('x2') })   # paste the output after ARTEX_RUNNER_TOKEN=
```

這兩個 build 指令都是必要的：`artex-worker` 與 `artex-egress-proxy` 是 Runner 為每個任務建立實例時所需的 build-only 服務，直接執行 `docker compose up -d --build` 會略過它們（第一個任務就會因 `No such image: artex-egress-proxy:local` 而失敗，見 #900）。

開啟 <http://localhost:8787>，貼上 setup token，然後設定控制台密碼。

檢查服務狀態：

```bash
docker compose ps
docker compose port artex 8787
curl -sS http://127.0.0.1:8787/api/health
```

`/api/health` 在未登入狀態下會回應 `{"ok":true}`。`docker compose port` 應該會顯示 `127.0.0.1:8787`。

### Windows 與 macOS 上的 Docker Desktop

Docker Desktop 處理主機 bind mount 的方式會導致 Agent 隔離自我測試失敗，使 `artex` 容器因 `self-test failed` 而陷入重啟迴圈。請疊加具名磁碟區（named-volume）設定檔：

```bash
# From this checkout — the build-only sandbox images need an explicit build (#900):
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d
```

後續指令（`logs`、`up -d artex`、`down`）請沿用相同的 `-f` 參數組合。在 Windows 上，`./install.sh`（Git Bash）會透過在 `.env` 設定 `COMPOSE_FILE` 自動疊加此覆寫檔，後續的 `docker compose` 指令與 `./update.sh` 都會讀取它。若 `./keys` 已經保存了 bind mount 部署的金鑰，腳本會將 `COMPOSE_FILE` 留空：請先依下方 README 章節將金鑰匯入磁碟區，再自行設定。在 WSL2 內的 Docker Engine 若將儲存庫放在 `/mnt/c` 下也會遇到同樣問題：請使用覆寫檔，或將 checkout 移至 WSL2 原生檔案系統。既存 `keys` 與 `data` 目錄的遷移方式，請見 README 中的[Windows 與 macOS 上的 Docker Desktop](README.zh-TW.md#windows-與-macos-上的-docker-desktop)章節。

### 從其他機器存取

控制台預設綁定在 `127.0.0.1`。當 ARTEX 執行於 WSL 而你想從 Windows、遠端伺服器或其他主機存取時，可以維持 loopback 綁定並透過 SSH 通道連線：

```bash
ssh -L 8787:127.0.0.1:8787 user@server
```

接著在你的機器上開啟 <http://localhost:8787>；或者刻意將其對外暴露：

```bash
# .env
ARTEX_BIND_ADDR=0.0.0.0
```

```bash
docker compose up -d artex
```

請務必只在防火牆或反向代理伺服器後方對外暴露。Setup token 僅保護首次啟用時的認領流程，不會保護之後的控制台。

## 其他安裝方式

- 預先建置執行檔與發行封存檔：請見[安裝](README.zh-TW.md#安裝)中的選項 3 與選項 5。
- 從原始碼建置執行檔：請見同一章節中的選項 4。
- 預先建置的 GHCR 映像檔：`0.7.1` 及之後版本已發布並支援匿名拉取；請見[從預先建置映像檔啟動 Compose](README.zh-TW.md#從預先建置映像檔啟動-compose)。
- Kubernetes：[`deploy/helm/artex`](deploy/helm/artex/README.md) 中的 Helm chart 會以 Kubernetes 後端執行面板、PostgreSQL 與沙箱 Runner：每個任務執行於獨立的 Pod 中，且不掛載任何容器執行環境 socket。需要 Kubernetes 1.31 以上版本、會強制執行 NetworkPolicy 的 CNI，以及 `0.7.2` 以上版本的映像檔。

## 疑難排解

### `required variable ARTEX_RUNNER_TOKEN is missing a value`

Compose 會在建置或啟動任何服務前停止，因為 `.env` 不存在，或其中的 `ARTEX_RUNNER_TOKEN=` 行是空的。`.env.example` 不含 token，只有 `install.sh` 與 `update.sh` 會產生它。請從 checkout 目錄執行 Compose，若 `.env` 不存在請先建立，並依[選項 2](#選項-2手動執行-docker-compose)設定 token（該節也包含 Windows 的 PowerShell 指令）。請直接貼上印出的實際值：Compose 不會執行 `.env` 中的任何指令，因此 `ARTEX_RUNNER_TOKEN=$(openssl rand -hex 32)` 這類寫法會在啟動時被拒絕。

若 `.env` 中已填入 token 卻仍出現相同訊息，代表 shell 環境本身有一個空的 `ARTEX_RUNNER_TOKEN`，而 Compose 會優先讀取 shell 環境而非 `.env`。請以 `unset ARTEX_RUNNER_TOKEN`（PowerShell 為 `Remove-Item Env:ARTEX_RUNNER_TOKEN`）清除它。

### `http://localhost:8787` 沒有回應

1. `docker compose ps` 必須顯示 `postgres` 與 `artex` 為執行中狀態，而非重新啟動中。
2. `docker compose port artex 8787` 必須顯示連接埠對應。若沒有任何輸出，表示你啟動了錯誤的 Compose 檔案，或某個覆寫設定移除了連接埠。
3. 在 Docker 主機上執行 `curl -sS http://127.0.0.1:8787/api/health`。若回傳 `{"ok":true}`，表示 ARTEX 已啟動，問題出在網路或瀏覽器。
4. 檢視啟動日誌：`docker compose logs --tail=120 artex`。請勿分享 setup token。
5. 若瀏覽器不在 Docker 主機上，請見[從其他機器存取](#從其他機器存取)。

### `artex` 容器不斷重啟

請在日誌中搜尋 `self-test failed` 或 `crash`。在 Docker Desktop 上，或 WSL2 內的 Docker Engine 搭配 `/mnt/c` 時，請使用 [Desktop 覆寫檔](#windows-與-macos-上的-docker-desktop)。在原生 Linux 上，請確認 `./data`、`./keys` 與 `./skills` 位於會強制執行 POSIX 擁有權的檔案系統上，而非 Windows 或 9p 掛載。

### SELinux 拒絕存取 `./data`、`./keys` 或 `./skills`

在啟用 SELinux enforcing 的 Fedora、RHEL、Rocky 或 Alma 上，bind mount 需要標籤。請疊加選用的覆寫檔，它會對 `./data` 與 `./keys` 套用私有的 `:Z` 標籤，讓只有 ARTEX 容器可以讀取金鑰，並對沙箱 Worker 也會讀取的 `./skills` 套用共用的 `:z` 標籤：

```bash
docker compose -f docker-compose.yml -f docker-compose.selinux.yml up -d
```

請勿對 `./data` 或 `./keys` 加上 `:z`：共用標籤會讓主機上的其他容器都能讀取加密金鑰。基於同樣原因，請勿將機密資料放入 `./skills`。共用標籤也會讓其他容器中的程序在檔案權限允許時寫入 `./skills`。

`./skills` 中的檔案仍可能帶有沙箱 Worker 無法讀取的標籤。在面板中建立的 skill（新 skill 或其中的新檔案）可能會拿到面板容器的私有標籤，而在主機上移入 `./skills` 的檔案會保留原本的標籤（`mv` 與 `cp -a` 會保留原標籤，覆寫既有檔案亦然；只有在該處新建或複製的新檔案才會取得共用標籤）。重新啟動容器未必能修復此問題：Podman 會略過對已經重新標記過的磁碟區進行標記。請在主機上重新標記該目錄樹（若 `./skills` 是符號連結，`-H` 會跟隨它），然後確認檔案顯示為 `container_file_t:s0`：

```bash
sudo chcon -R -H -t container_file_t -l s0 ./skills
ls -RZ ./skills/
```

### `docker buildx version` 失敗

請安裝 buildx 外掛：

- Debian/Ubuntu：`sudo apt-get install docker-buildx-plugin`
- Fedora：`sudo dnf install docker-buildx-plugin`
- macOS 搭配 Colima：`brew install docker-buildx`

### 本機建置停在 `agent isolation self-test failed`

在 Docker 之外啟動的執行檔（`./install.sh` 選項 2、`./start.sh`、`./artex`）會以非特權執行器（uid 10001）執行 Agent 程序，且在無法驗證該隔離狀態時採 fail-closed 拒絕啟動：

- `the server is not root` 或 `the privilege drop is off`：請以 root 身分啟動 ARTEX，例如 `sudo ./start.sh`。
- `the probe did not run through the Bash shim: exit status 126 ... Permission denied`：金鑰目錄正是 `artex` 執行檔所在目錄，伺服器會將其設為 0700，導致執行器無法執行該執行檔。從此 checkout 建置的版本預設會使用執行檔旁的 `keys/`。若為舊版建置，請先將既有的 `jwt.key` 與 `secret.key` 移至 `keys/`（若缺少 `secret.key`，已儲存的機密將無法解密），執行一次 `chmod 755` 開放執行檔所在目錄權限，再以 `ARTEX_JWT_KEY_DIR="$PWD/keys"` 啟動。

### `fork/exec /usr/bin/bash: no such file or directory`

Agent 的 Bash 工具會在執行你的指令前啟動 `bash`，因此你的指令實際上並未執行。這是主機或映像檔問題，而非指令錯誤。請在容器內或主機上檢查：

```bash
ls -l /usr/bin/bash /bin/bash /bin/sh
file /usr/bin/bash
ldd /usr/bin/bash
```

若缺少 bash 請安裝（Debian/Ubuntu 使用 `apt-get install -y bash`，Alpine 使用 `apk add bash`）。若只存在 `/bin/bash`，請以 root 身分執行 `ln -s /bin/bash /usr/bin/bash` 建立預期路徑，或改用已內建 bash 的官方 Docker 映像檔。修復後請重新啟動 ARTEX。

### 右上角顯示 `dev`

`dev` 表示此建置未帶入版本戳記，並不代表位於不同分支。在目前 `main` 分支透過 `install.sh` 或 `update.sh` 建置的 checkout 會分別從 `git describe` 與 `git rev-parse HEAD` 寫入 `ARTEX_VERSION` 與 `ARTEX_REVISION`。若要辨識較舊的本機建置，請在其來源 checkout 中執行 `git describe --tags --always --dirty` 或 `git rev-parse HEAD`。若已無 checkout，映像檔 ID 與建置日期會是僅存的辨識資訊。

### 連接埠 8787 或 8788 已被佔用

請停止佔用連接埠的程序（`ss -ltnp | grep 8787`），或在 `docker-compose.yml` 中更改主機端的連接埠對應。容器端維持為 8787。

### 遺失 setup token

Token 會在啟動時印出。可從目前容器日誌重新讀取：

```bash
docker compose logs artex | grep -i "setup token"
```

若首次設定已完成，請改用控制台密碼。重新啟動服務不會重設既有密碼。

### 無法拉取 GHCR 映像檔

`ghcr.io/baarai/artex:0.7.2` 不需要 GHCR 憑證即可拉取。出現 `denied` 錯誤表示標籤拼錯，或早於首次發布日期：請將 `ARTEX_IMAGE_TAG` 設為已發布的標籤（`0.7.2` 或 `latest`），或改用[選項 2](#選項-2手動執行-docker-compose)的原始碼建置方式。

## 更新與備份

從 checkout 建置的版本可使用 `./update.sh` 更新，或在 `git pull` 後以[選項 2](#選項-2手動執行-docker-compose)中的兩個 `docker compose … build` 指令重新建置映像檔（含 `--profile build-only` 的指令也會一併重建各任務的沙箱映像檔），再執行 `docker compose up -d`。請備份 PostgreSQL、`./data` 與 `./keys`：詳見[備份](README.zh-TW.md#備份)。缺少 `keys/secret.key` 的資料庫傾印檔無法還原加密的機密資料。

## 取得協助

開啟安裝問題 Issue 時，請附上作業系統、Docker 環境、安裝方式、`docker compose ps`、確切錯誤訊息與最後 120 行日誌。張貼前請先移除 setup token、密碼、API 金鑰與目標資料。Issue 表單會引導你填寫這些欄位。
