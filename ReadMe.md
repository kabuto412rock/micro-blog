# MicroBlog

[![CI](https://github.com/kabuto412rock/micro-blog/actions/workflows/ci.yml/badge.svg)](https://github.com/kabuto412rock/micro-blog/actions/workflows/ci.yml)

使用 Go、Gin 與 MySQL 的微型部落格。

不只保存文章，也保存想法怎麼改變：每次修改都會留下版本，可以回顧當時寫了什麼、為什麼改變。

![想法版本史：拖動滑桿回顧每個版本，並標出新增和刪去的文字](docs/images/history.png)

| 公開首頁 | 編輯時同步預覽 Markdown |
| --- | --- |
| ![公開首頁列出最新文章](docs/images/home.png) | ![左邊編輯 Markdown，右邊顯示預覽](docs/images/editor.png) |

## 功能實現

1. 公開首頁 `/` 與單篇文章頁 `/articles/:id` 不需登入，文章以 Markdown 顯示，網址可直接分享。作者可以逐篇決定是否公開。
1. 文章列表與分頁。Vue 與 TypeScript 文章頁透過 Huma REST API 查詢、新增、編輯和刪除文章。
2. 網頁登入和登出使用 Cookie session，REST API 使用短效 JWT。
3. 新帳號須完成電子郵件驗證。舊帳號可登入綁定信箱，並用已驗證的信箱重設密碼。
4. 密碼以 bcrypt 雜湊後儲存，網頁表單與登出(`POST /logout`)都須通過 CSRF 驗證。

## 開發環境要求
- 安裝[Docker Desktop](https://www.docker.com/products/docker-desktop/)
- 開發編輯器[VSCode](https://code.visualstudio.com/)安裝插件[Remote Development](https://marketplace.visualstudio.com/items?itemName=ms-vscode-remote.vscode-remote-extensionpack) (讀取.devcontainer設定)

## 啟動專案
0. 將專案複製到電腦中
    ```bash
    git clone https://github.com/kabuto412rock/micro-blog.git 
    ```
1. 在專案根目錄建立本機環境變數檔。命令會產生密碼與金鑰，並設定只有目前使用者可讀寫。檔案已加入 `.gitignore`，請勿 commit。
    ```bash
    make setup
    ```
    `make setup` 只在檔案不存在時建立 `.devcontainer/.env`。再次執行會保留現有設定。產生的值如下：

    | 變數 | 說明 |
    | --- | --- |
    | `MYSQL_ROOT_PASSWORD` | MySQL root 密碼 |
    | `MYSQL_PASSWORD` | Server 連線用的 DB 使用者密碼，**至少 32 bytes** |
    | `SESSION_SECRET` | Cookie Session 簽章金鑰，**至少 32 bytes** |
    | `CSRF_SECRET` | CSRF token secret，**至少 32 bytes** |
    | `COOKIE_SECURE` | 以 HTTPS 提供服務時設為 `true`，cookie 會加上 `Secure`；本機 HTTP 開發維持 `false` |

    > `SESSION_SECRET`、`CSRF_SECRET`、`MYSQL_PASSWORD` 缺少或短於 32 bytes 時，Server 會直接啟動失敗。  
    > MySQL 只在資料卷第一次建立時套用帳密。重建容器時會保留既有資料卷與資料庫密碼。若修改 `.env`，請重新建置容器(`Dev Containers: Rebuild Container`)讓新設定傳入容器；若已初始化資料卷，也要同步更新 MySQL 內的帳密。
2. 使用VSCode開啟專案，按下快捷鍵`F1`，選擇`dev containers: Reopen in Container`
3. 上述內容成功後進到容器，執行以下指令
    ```bash
    cd micro-blog  # 進到專案資料夾
    make frontend # 安裝鎖定版本的依賴並建置 Vue 文章頁
    make dev # 將程式碼編譯成執行檔並執行Server :8080，當程式碼變動則重新編藝並執行
    make build # 單純在bin/編譯成執行檔
    ```
4. `make dev` 啟動完成後，在電腦的瀏覽器開啟 <http://localhost:8080>。

    網站在容器內執行，由 VS Code 將 8080 轉發到電腦。若瀏覽器顯示 `ERR_CONNECTION_REFUSED`：
    - 在 VS Code 下方的 **Ports（連接埠）** 分頁確認有 8080。沒有的話，選擇 **Forward a Port（轉送連接埠）** 並輸入 `8080`。
    - 以 **Forwarded Address（轉送的位址）** 欄顯示的網址為準。電腦的 8080 已被占用時，VS Code 會改用其他連接埠。
> 欲修改Server和DB的一般設定，請查看[config.yaml](./config.yaml)；密碼與金鑰只從環境變數讀取  
> 已改為使用VSCode的 devcontainer容器啟動

Dev Container 已安裝 GitHub CLI。要在容器裡推送或開 pull request，先登入一次；重建容器後需要重新登入。

```bash
gh auth login --hostname github.com --git-protocol https --scopes workflow --web && gh auth setup-git
```

## 部署到正式環境

以 Docker Compose 執行網站、MySQL 和自動申請 HTTPS 憑證的 Caddy，預設關閉註冊。步驟、備份與還原方式見[部署說明](./deploy/README.md)。

`config.yaml` 的設定可以用環境變數 `SERVER_HOST`、`SERVER_PORT`、`MYSQL_DATABASE_HOST`、`MYSQL_DATABASE`、`MYSQL_USER` 取代。

## 桌面版

`desktop/` 是 Windows 桌面程式，可以離線記下日常想法，資料只存在自己的電腦。用法見 [`desktop/README.md`](desktop/README.md)。

## 前後端架構

- `frontend/` 是獨立的 Vue、TypeScript、Vite 前端，文章頁只透過 JSON API 讀寫資料。
- Go 後端使用 Huma 定義文章和登入者資料的 API，並沿用 Gin 路由提供登入、註冊、郵件驗證與密碼重設頁面。登入、註冊及交換 JWT 的 JSON 路由仍使用既有 URL。
- `internal/article/` 定義文章用例和儲存介面。Huma 負責請求、回應與 OpenAPI，MySQL 透過 GORM 實作該介面。文章用例可以用 `go test ./internal/article` 獨立測試。
- `internal/account/` 定義帳號用例，包含註冊、登入、綁定信箱與密碼重設，以及儲存和寄信介面。MySQL 實作在 `internal/model/`，SMTP 實作在 `internal/mailer/`。
- `internal/controller/` 只處理 HTTP，透過上述用例讀寫資料，不直接接觸資料庫。`internal/architecture_test.go` 會檢查這些依賴方向。各元件在 `cmd/micro-blog/wire.go` 組裝，修改後請執行 `make wire`。
- `make frontend` 把前端輸出到 `frontend/dist/`。Go 從同一個來源提供 `/list` 和前端靜態檔，從 `/login` 登入後會直接進入新版文章頁。尚未建置前端時，`/list` 仍可使用原有的 Go 模板。

Dev Container 提供 Node.js 26。已有容器可執行 **Dev Containers: Rebuild Container** 加入 Node，也可以在已安裝 Node.js 的 WSL 主機執行 `make frontend`。要開發前端時，先保持 `make dev` 執行，再執行 `npm --prefix frontend run dev`，並開啟 [Vite 文章頁](http://localhost:5173/studio/)。Vite 將 API 與帳號頁請求轉送到 Go。

修改後可在 Dev Container 執行 `go test ./...`，以及 `npm --prefix frontend run build` 檢查前端型別和建置。

`go test ./...` 預設略過需要 MySQL 的測試。在 Dev Container 執行下面的命令可以一併測試。測試會建立自己的暫時資料庫並在結束後刪除，不會使用開發資料。

```bash
TEST_MYSQL_ADDR=db:3306 TEST_MYSQL_USER=root TEST_MYSQL_PASSWORD="$MYSQL_ROOT_PASSWORD" go test ./...
```

每個 pull request 和推送到 `master` 的變更，都會由 [GitHub Actions](.github/workflows/ci.yml) 執行格式檢查、`go vet`、含 MySQL 的測試，以及前端建置。

## 公開文章

- 在文章工作區新增或編輯文章時，用「公開，不用登入也能閱讀」決定誰能看到。沒有勾選的文章只有登入者能讀取，訪客開啟網址會看到 404。
- 升級前的文章不會自動公開，作者可逐篇開啟。這些文章沒有記錄撰寫時間，升級時會以最後編輯時間代替。
- 首頁依撰寫時間排序，編輯舊文章不會改變順序。日期以台灣時間顯示。
- 內容支援 GitHub 風格的 Markdown。新增和編輯時可即時預覽，寬螢幕左右並排，手機可切換「編輯」和「預覽」。預覽、工作區的文章列表與公開文章頁使用同一套轉換和樣式。文章裡的 HTML 標籤會顯示成文字，不會執行。
- 尚未建置前端時使用的舊模板沒有公開選項，新文章都不公開。

## 想法版本史

- 每次修改標題或內容都會留下一個版本。編輯時可以寫下「為什麼改變想法」，只調整公開狀態不會新增版本。
- `/articles/:id/history` 以時間軸回顧每個版本，並標出和前一版或目前版本的差異。
- 訪客只看得到公開期間的版本，公開之前的版本只有作者能看。文章取消公開後，所有版本也會隱藏。
- **修改文章不會移除舊內容。** 若曾公開不該公開的文字，請在該版本選擇「移除這個版本」。刪除文章會一併刪除所有版本。
- 升級前的文章以當時的內容作為第 1 版，更早的修改沒有紀錄。

### 儲存方式

- 目前的文章存在 MySQL 的 `articles` 表，所有版本存在 `article_revisions` 表，以 `article_id` 和從 1 開始遞增的 `number` 識別。
- 每個版本都保存**完整的標題和內容**，以及修改說明、是否公開和建立時間，不是只存改動的部分。因此移除其中一個版本不會影響其他版本。
- 文章和新版本在同一個資料庫交易中寫入，不會只成功一半。
- 差異不會儲存，開啟歷史頁時才比對。

## 註冊與驗證

在網頁註冊新帳號後，開啟 [Mailpit 開發信箱](http://localhost:8025)，從驗證信開啟連結、確認電子郵件，再回到網站登入。連結可使用一次，有效期為 24 小時。使用相同帳號、電子郵件和密碼重新送出註冊，可以補寄驗證信。

已有開發容器時，執行 **Dev Containers: Rebuild Container** 啟動 Mailpit。現有 `.env` 可以繼續使用。

部署時，請設定 `APP_ENV=production`、`APP_BASE_URL` 為站點的 HTTPS 網址，並設定 `SMTP_HOST`、`SMTP_PORT`、`SMTP_FROM` 和 `SMTP_TLS=true`。若郵件伺服器需要登入，再設定 `SMTP_USERNAME` 和 `SMTP_PASSWORD`。HTTPS 站點也請設定 `COOKIE_SECURE=true`。

## 登入保護

- 登入失敗時，登入頁會顯示原因並保留帳號。帳號不存在和密碼錯誤使用相同的訊息。
- 同一來源 IP 在 15 分鐘內，對同一帳號失敗 5 次或總共失敗 30 次後，需等待才能再試。網頁和 API 共用次數，API 回傳 `429` 和 `Retry-After`。登入成功後，該帳號的失敗次數歸零。
- 次數存在記憶體，重新啟動後歸零，多個伺服器之間也不共用。
- 來源 IP 預設取自直接連線的位址。部署在反向代理後面時，請將代理的 IP 或網段設為 `TRUSTED_PROXIES`（以逗號分隔），網站才會採用它提供的 `X-Forwarded-For`；否則所有訪客會共用次數。

## 其他安全設定

- 新密碼至少 10 個字。既有帳號仍可用原本的密碼登入。
- 同一來源 IP 每小時最多註冊 5 次。設定 `REGISTRATION_ENABLED=false` 可以關閉註冊，既有帳號不受影響。
- 所有回應都有內容安全政策（CSP）等瀏覽器安全標頭。`COOKIE_SECURE=true` 時另外加上 HSTS，要求瀏覽器在 30 天內只用 HTTPS 連線。
- 請求內容最大 2 MB，過慢或閒置的連線會自動中斷。
- `go.mod` 的 `toolchain` 指定含安全修正的 Go 版本，`make build` 和 `make dev` 會自動下載。執行 `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` 可以檢查已知漏洞。

## 綁定信箱與重設密碼

- 舊帳號登入後可開啟 **電子郵件設定**，輸入目前密碼及想綁定的信箱，再從確認信完成綁定。
- 從登入頁開啟 **忘記密碼**，輸入已驗證的信箱。重設連結有效 30 分鐘，只能使用一次。設定新密碼後，先前的網頁登入和 API token 都會失效，請用新密碼登入。

## REST API

下列路徑都以 `/api/v1` 開頭。登入或交換 JWT 後，對文章端點送出 `Authorization: Bearer <access_token>`。

文章 API 的合約與互動文件可在 [OpenAPI JSON](http://localhost:8080/api/v1/openapi.json) 和 [API 文件](http://localhost:8080/api/v1/docs) 查看。

| 方法及路徑 | 用途 |
| --- | --- |
| `POST /register` | 註冊並寄送驗證信。JSON 欄位為 `userID`、`username`、`email`、`password`。 |
| `POST /login` | 使用 `userID` 和 `password` 取得 JWT。 |
| `GET /token` | 用網頁登入的 Cookie session 取得 JWT。 |
| `GET /csrf-token` | 取得目前 session 的 CSRF token，供網頁送出 `POST /logout` 時放在 `_csrf` 欄位。不需要 JWT。 |
| `GET /me` | 取得登入者的帳號名稱和顯示名稱。 |
| `GET /articles?pageIndex=1&pageSize=5` | 取得分頁文章列表。每篇另含 `content_html`，是 `content` 轉換後的 HTML。 |
| `GET /articles/:id` | 取得單篇文章。 |
| `POST /articles` | 新增文章。JSON 欄位為 `title`、`content`，以及選填的 `public`（預設 `false`）。 |
| `POST /articles/preview` | 將 JSON 欄位 `content` 的 Markdown 轉成 HTML，不會儲存。 |
| `PATCH /articles/:id` | 編輯自己的文章。JSON 欄位為 `title`、`content`，以及選填的 `public`（省略時維持原狀）和 `note`（修改原因，最多 200 字）。 |
| `DELETE /articles/:id` | 刪除自己的文章。 |

`POST /login` 和 `GET /token` 回傳 `access_token`、`token_type` 和 `expires_in`。JWT 有效 15 分鐘。網頁將 JWT 留在記憶體，重新載入頁面後會用現有的 session 再取得。
