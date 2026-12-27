# MicroBlog

## a bolg server using Gin framework written in Go and MySQL database

## 功能實現

1. 文章CRUD(Create, Read, Update, Delete)
2. 基本使用者登入、登出、session驗證
3. 密碼以 bcrypt 雜湊後存到資料庫
4. 註冊帳號(無Email驗證，單純新增帳號)
5. 基本防範XSS、CSRF攻擊
## 未來目標
1. 將PostForm 改成使用AJax的方式更新資料。
2. 使用JWT token授權取得資料
3. 註冊新帳號(預計使用Email驗證)
4. 將model介面都改成REST API形式配合第一項執行

## 開發環境要求
- 安裝[Docker Desktop](https://www.docker.com/products/docker-desktop/)
- 開發編輯器[VSCode](https://code.visualstudio.com/)安裝插件[Remote Development](https://marketplace.visualstudio.com/items?itemName=ms-vscode-remote.vscode-remote-extensionpack) (讀取.devcontainer設定)

## 啟動專案
0. 將專案複製到電腦中
    ```bash
    git clone https://github.com/kabuto412rock/micro-blog.git 
    ```
1. 建立環境變數檔(此檔含密碼與金鑰，已被 `.gitignore` 排除，請勿 commit)
    ```bash
    cp .devcontainer/.env.example .devcontainer/.env
    ```
    用 `openssl rand -hex 32` 分別產生隨機值，填入 `.devcontainer/.env` 中的：

    | 變數 | 說明 |
    | --- | --- |
    | `MYSQL_ROOT_PASSWORD` | MySQL root 密碼 |
    | `MYSQL_PASSWORD` | Server 連線用的 DB 使用者密碼，**至少 32 bytes** |
    | `SESSION_SECRET` | Cookie Session 簽章金鑰，**至少 32 bytes** |
    | `CSRF_SECRET` | CSRF token secret，**至少 32 bytes** |
    | `COOKIE_SECURE` | 以 HTTPS 提供服務時設為 `true`，cookie 會加上 `Secure`；本機 HTTP 開發維持 `false` |

    > `SESSION_SECRET`、`CSRF_SECRET`、`MYSQL_PASSWORD` 缺少或短於 32 bytes 時，Server 會直接啟動失敗。  
    > MySQL 只在資料卷第一次建立時套用 `MYSQL_PASSWORD`；若已有舊的 `mysql-data` 資料卷，修改密碼後需重建資料卷(`docker volume rm` 對應的 volume)或在 MySQL 內用 `ALTER USER` 更新密碼。  
    > 修改 `.env` 後需重新建置容器(`Dev Containers: Rebuild Container`)才會生效。
2. 使用VSCode開啟專案，按下快捷鍵`F1`，選擇`dev containers: Reopen in Container`
3. 上述內容成功後進到容器，執行以下指令
    ```bash
    cd micro-blog  # 進到專案資料夾
    make dev # 將程式碼編譯成執行檔並執行Server :8080，當程式碼變動則重新編藝並執行
    make build # 單純在bin/編譯成執行檔
    ```
> 欲修改Server和DB的一般設定，請查看[config.yaml](./config.yaml)；密碼與金鑰只從環境變數讀取  
> 已改為使用VSCode的 devcontainer容器啟動

## 介面說明