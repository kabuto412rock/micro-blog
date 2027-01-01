# 部署到正式環境

這裡的設定會在一台主機上執行三個容器：

| 容器 | 用途 | 對外開放 |
| --- | --- | --- |
| `caddy` | 自動申請 HTTPS 憑證，將訪客的請求轉給網站 | 80、443 |
| `app` | MicroBlog 網站 | 否 |
| `db` | MySQL 資料庫 | 否 |

預設**關閉註冊**，只有你建立的帳號可以登入和寫文章。任何人都能閱讀公開的文章。

## 需要準備

- 一台 Linux 主機，安裝 [Docker Engine](https://docs.docker.com/engine/install/) 與 Docker Compose。映像在主機上建置，建議至少 2 GB 記憶體。
- 一個網域，將 DNS 的 A 紀錄指向主機的 IP。
- 防火牆開放 80 和 443。Caddy 需要這兩個連接埠才能申請憑證。

## 第一次部署

在主機上執行：

1. 取得程式碼。
    ```bash
    git clone https://github.com/kabuto412rock/micro-blog.git && cd micro-blog
    ```
2. 建立設定，將 `blog.example.com` 換成你的網域。密碼與金鑰會重新隨機產生，存在只有你能讀取的 `deploy/.env`。
    ```bash
    deploy/setup.sh blog.example.com
    ```
3. 建置並啟動。
    ```bash
    docker compose -f deploy/compose.yml up -d --build --wait
    ```
4. 建立你的帳號，依提示輸入密碼（至少 10 個字）。
    ```bash
    deploy/create-user.sh alice "Alice" alice@example.com
    ```
5. 開啟 `https://你的網域/login` 登入。

請將 `deploy/.env` 另外保存在安全的地方，例如密碼管理員。不要沿用開發環境的密碼。

## 備份與還原

備份存在 `deploy/backups/`，內含所有文章（包括未公開的）、信箱和密碼雜湊，請勿公開。

```bash
deploy/backup.sh
```

備份和資料庫在同一台主機上，主機損壞時會一起遺失，請定期複製到別的地方。腳本不會刪除舊備份，請留意磁碟空間。要每天凌晨 3 點自動備份，執行 `crontab -e` 並加入（路徑換成實際位置）：

```
0 3 * * * /home/you/micro-blog/deploy/backup.sh
```

還原會**取代目前的文章和帳號**。腳本會先備份目前的資料，還原期間網站會暫停。

```bash
deploy/restore.sh deploy/backups/檔名.sql.gz
```

## 更新

先備份，再取得新版本並重新建置。更新時網站會短暫中斷。

```bash
deploy/backup.sh && git pull && docker compose -f deploy/compose.yml up -d --build --wait
```

## 寄信與開放註冊

沒有設定寄信服務時，網站可以正常閱讀和寫作，但無法寄出驗證信和重設密碼信。要使用這些功能，在 `deploy/.env` 填入 `SMTP_*`。郵件伺服器需支援 STARTTLS，通常是連接埠 587。

確認寄信正常後，才能將 `REGISTRATION_ENABLED` 改為 `true` 開放註冊。開放後任何人都能發表公開文章，請先想好如何處理不當內容。

修改 `deploy/.env` 後，重新執行 `docker compose -f deploy/compose.yml up -d --wait` 套用。`MYSQL_PASSWORD` 和 `MYSQL_ROOT_PASSWORD` 只在第一次建立資料庫時套用，之後只改檔案會讓網站無法連線。

## 問題排解

- 查看狀態與紀錄：
    ```bash
    docker compose -f deploy/compose.yml ps
    ```
    ```bash
    docker compose -f deploy/compose.yml logs --tail 100
    ```
- **無法取得 HTTPS 憑證**：確認網域已指向這台主機，而且 80 和 443 沒有被防火牆或其他程式擋住。
- **網路建立失敗，出現 `Pool overlaps`**：預設網段 `172.31.250.0/24` 和主機現有的網路重疊。在 `deploy/.env` 加上未使用的網段，例如 `WEB_SUBNET=172.31.251.0/24`。
- **登入次數限制影響到所有訪客**：主機有 IPv6 但 Docker 沒有啟用 IPv6 時，IPv6 訪客會被視為同一個來源。只使用 A 紀錄、不設定 AAAA 紀錄即可避免。
- 停止網站（保留資料）：`docker compose -f deploy/compose.yml down`。**不要加上 `-v`，它會刪除資料庫。**
