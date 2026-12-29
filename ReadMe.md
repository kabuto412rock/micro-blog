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
    make dev # 將程式碼編譯成執行檔並執行Server :8080，當程式碼變動則重新編藝並執行
    make build # 單純在bin/編譯成執行檔
    ```
> 欲修改Server和DB的一般設定，請查看[config.yaml](./config.yaml)；密碼與金鑰只從環境變數讀取  
> 已改為使用VSCode的 devcontainer容器啟動

## 介面說明
