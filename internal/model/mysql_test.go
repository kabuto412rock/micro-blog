package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/kabuto412rock/microblog/internal/account"
	"github.com/kabuto412rock/microblog/internal/article"
	cfg "github.com/kabuto412rock/microblog/internal/config"
)

// newTestDatabase 在 TEST_MYSQL_ADDR 指定的 MySQL 建立專用的暫時資料庫，測試結束後刪除。
// 沒有設定時略過測試。setup 會在建立資料表之前執行，可用來準備舊版資料。
func newTestDatabase(t *testing.T, setup ...string) *MyDB {
	t.Helper()
	address := os.Getenv("TEST_MYSQL_ADDR")
	if address == "" {
		t.Skip("TEST_MYSQL_ADDR is not set")
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatalf("TEST_MYSQL_ADDR: %v", err)
	}
	config := &cfg.Config{}
	config.Database.Host, config.Database.Port = host, port
	config.Database.User = os.Getenv("TEST_MYSQL_USER")
	config.Database.Pass = os.Getenv("TEST_MYSQL_PASSWORD")
	config.Database.DBName = fmt.Sprintf("microblog_test_%d", time.Now().UnixNano())

	driver := mysqlDriver.NewConfig()
	driver.Net, driver.Addr = "tcp", address
	driver.User, driver.Passwd = config.Database.User, config.Database.Pass
	admin, err := sql.Open("mysql", driver.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	admin.SetMaxOpenConns(1) // USE 只影響目前的連線
	t.Cleanup(func() { _ = admin.Close() })
	if _, err := admin.Exec("CREATE DATABASE " + config.Database.DBName + " CHARACTER SET utf8mb4"); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP DATABASE " + config.Database.DBName); err != nil {
			t.Errorf("drop test database: %v", err)
		}
	})
	for _, statement := range append([]string{"USE " + config.Database.DBName}, setup...) {
		if _, err := admin.Exec(statement); err != nil {
			t.Fatalf("prepare test database: %v", err)
		}
	}

	db, err := New(config)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() {
		if connection, err := db.DB.DB(); err == nil {
			_ = connection.Close()
		}
	})
	return db
}

func TestMySQLUpgradesArticlesWithoutCreationTime(t *testing.T) {
	db := newTestDatabase(t,
		"CREATE TABLE users (user_id varchar(255), name varchar(255), password varchar(255), token varchar(255), UNIQUE KEY idx_users_user_id (user_id))",
		"CREATE TABLE articles (article_id bigint AUTO_INCREMENT PRIMARY KEY, user_id varchar(255), title longtext, content longtext, edit_time datetime(3) NULL, KEY idx_articles_user_id (user_id))",
		"INSERT INTO users (user_id, name, password, token) VALUES ('alice', 'Alice', 'hash', '')",
		"INSERT INTO articles (user_id, title, content, edit_time) VALUES ('alice', '舊文章', '內容', '2020-02-10 17:00:00')",
	)
	repo := NewArticleRepository(db)

	value, err := repo.Get(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2020, 2, 10, 17, 0, 0, 0, time.UTC)
	if value.Title != "舊文章" || value.AuthorName != "Alice" || value.Public || !value.CreateTime.Equal(want) {
		t.Errorf("upgraded article = %+v; want non-public and created at %v", value, want)
	}
	if _, err := repo.GetPublic(context.Background(), 1); !errors.Is(err, article.ErrNotFound) {
		t.Errorf("GetPublic error = %v, want ErrNotFound", err)
	}
	if err := backfillRevisions(db.DB); err != nil { // 每次啟動都會執行，不可重複新增
		t.Fatal(err)
	}
	revisions, err := repo.ListRevisions(context.Background(), 1)
	if err != nil || len(revisions) != 1 || revisions[0].Number != 1 || revisions[0].Public || !revisions[0].CreateTime.Equal(want) {
		t.Errorf("upgraded revisions = %+v, %v; want one non-public revision", revisions, err)
	}
}

func TestMySQLArticleHistory(t *testing.T) {
	ctx := context.Background()
	db := newTestDatabase(t)
	if err := NewAccountRepository(db).CreatePending(ctx, registration("alice", "alice@example.com", "token")); err != nil {
		t.Fatal(err)
	}
	repo := NewArticleRepository(db)
	value, err := repo.Create(ctx, "alice", article.Draft{Title: "title", Content: "draft"})
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	update := func(draft article.Draft) article.Article {
		t.Helper()
		updated, found, err := repo.UpdateOwned(ctx, value.ID, "alice", draft)
		if err != nil || !found {
			t.Fatalf("UpdateOwned = %v, %v", found, err)
		}
		return updated
	}
	before := update(article.Draft{Title: "title", Content: "second"})
	// 只公開而沒有改內容時，不新增版本，也不更新編輯時間
	if published := update(article.Draft{Title: "title", Content: "second", Public: &yes}); !published.EditTime.Equal(before.EditTime) {
		t.Errorf("publishing changed the edit time from %v to %v", before.EditTime, published.EditTime)
	}
	update(article.Draft{Title: "Title", Content: "second", Note: "改成大寫"}) // 只差大小寫也是修改

	check := func(want string) {
		t.Helper()
		revisions, err := repo.ListRevisions(ctx, value.ID)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, revision := range revisions {
			got += fmt.Sprintf("%d %s %v %q;", revision.Number, revision.Title, revision.Public, revision.Note)
		}
		if got != want {
			t.Errorf("revisions = %s, want %s", got, want)
		}
	}
	check(`1 title false "";2 title true "";3 Title true "改成大寫";`)
	if revision, err := repo.GetRevision(ctx, value.ID, 1); err != nil || revision.Content != "draft" {
		t.Errorf("first revision = %+v, %v; want the original content", revision, err)
	}

	for _, test := range []struct {
		number int
		owner  string
		want   error
	}{
		{3, "alice", article.ErrLatestRevision},
		{2, "mallory", article.ErrNotFound},
		{9, "alice", article.ErrNotFound},
		{2, "alice", nil},
	} {
		if err := repo.DeleteRevisionOwned(ctx, value.ID, test.number, test.owner); !errors.Is(err, test.want) {
			t.Errorf("delete %d as %s: error = %v, want %v", test.number, test.owner, err, test.want)
		}
	}
	update(article.Draft{Title: "Title", Content: "third"})
	check(`1 title false "";3 Title true "改成大寫";4 Title true "";`)

	if found, err := repo.DeleteOwned(ctx, value.ID, "alice"); err != nil || !found {
		t.Fatalf("DeleteOwned = %v, %v", found, err)
	}
	check("")
}

func TestMySQLArticleVisibilityAndOwnership(t *testing.T) {
	ctx := context.Background()
	db := newTestDatabase(t)
	if err := NewAccountRepository(db).CreatePending(ctx, registration("alice", "alice@example.com", "token")); err != nil {
		t.Fatal(err)
	}
	repo := NewArticleRepository(db)
	yes, no := true, false
	create := func(title string, public *bool) article.Article {
		t.Helper()
		value, err := repo.Create(ctx, "alice", article.Draft{Title: title, Content: "body", Public: public})
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	first, private, second := create("first", &yes), create("private", nil), create("second", &yes)

	time.Sleep(5 * time.Millisecond) // 資料庫的時間只精確到毫秒，確保編輯時間較晚
	// 編輯較舊的文章後，公開列表仍依撰寫時間排序，工作區則依編輯時間排序
	updated, found, err := repo.UpdateOwned(ctx, first.ID, "alice", article.Draft{Title: "first edited", Content: "body"})
	if err != nil || !found || !updated.Public {
		t.Fatalf("UpdateOwned = %+v, %v, %v; want the article to stay public", updated, found, err)
	}
	assertIDs := func(name string, page article.Page, err error, want ...int) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for _, value := range page.Articles {
			got = append(got, value.ID)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) || page.TotalCount != int64(len(want)) {
			t.Errorf("%s = %v (total %d), want %v", name, got, page.TotalCount, want)
		}
	}
	page, err := repo.ListPublic(ctx, 1, 10)
	assertIDs("public list", page, err, second.ID, first.ID)
	page, err = repo.List(ctx, 1, 10)
	assertIDs("workspace list", page, err, first.ID, second.ID, private.ID)

	if _, found, err := repo.UpdateOwned(ctx, second.ID, "mallory", article.Draft{Title: "x", Content: "x", Public: &no}); err != nil || found {
		t.Errorf("update by another user = %v, %v; want not found", found, err)
	}
	if found, err := repo.DeleteOwned(ctx, second.ID, "mallory"); err != nil || found {
		t.Errorf("delete by another user = %v, %v; want not found", found, err)
	}
	if _, _, err := repo.UpdateOwned(ctx, second.ID, "alice", article.Draft{Title: "second", Content: "body", Public: &no}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetPublic(ctx, second.ID); !errors.Is(err, article.ErrNotFound) {
		t.Errorf("unpublished article: error = %v, want ErrNotFound", err)
	}
	if found, err := repo.DeleteOwned(ctx, second.ID, "alice"); err != nil || !found {
		t.Errorf("delete by owner = %v, %v; want deleted", found, err)
	}
}

func registration(userID, email, tokenHash string) account.Registration {
	return account.Registration{UserID: userID, Name: userID, Email: email, PasswordHash: "hash", TokenHash: tokenHash, ExpiresAt: time.Now().Add(time.Hour)}
}

func TestMySQLAccountTokensWorkOnce(t *testing.T) {
	ctx := context.Background()
	repo := NewAccountRepository(newTestDatabase(t))
	if err := repo.CreatePending(ctx, registration("alice", "alice@example.com", "verify")); err != nil {
		t.Fatal(err)
	}
	for name, duplicate := range map[string]account.Registration{
		"account": registration("alice", "other@example.com", "token-1"),
		"email":   registration("bob", "alice@example.com", "token-2"),
	} {
		if err := repo.CreatePending(ctx, duplicate); !errors.Is(err, account.ErrDuplicate) {
			t.Errorf("duplicate %s: error = %v, want ErrDuplicate", name, err)
		}
	}

	now := time.Now()
	if ok, err := repo.VerifyRegistration(ctx, "verify", now.Add(2*time.Hour)); err != nil || ok {
		t.Errorf("expired verification = %v, %v; want rejected", ok, err)
	}
	for _, want := range []bool{true, false} {
		if ok, err := repo.VerifyRegistration(ctx, "verify", now); err != nil || ok != want {
			t.Errorf("verification = %v, %v; want %v", ok, err, want)
		}
	}

	if ok, err := repo.QueuePasswordReset(ctx, "alice@example.com", "reset", now, now.Add(time.Hour), time.Minute); err != nil || !ok {
		t.Fatalf("queue reset = %v, %v; want queued", ok, err)
	}
	if ok, err := repo.QueuePasswordReset(ctx, "alice@example.com", "again", now, now.Add(time.Hour), time.Minute); err != nil || ok {
		t.Errorf("reset during cooldown = %v, %v; want rejected", ok, err)
	}
	for _, want := range []bool{true, false} {
		if ok, err := repo.CompletePasswordReset(ctx, "reset", "new hash", now); err != nil || ok != want {
			t.Errorf("complete reset = %v, %v; want %v", ok, err, want)
		}
	}
	value, err := repo.Get(ctx, "alice")
	if err != nil || value.PasswordHash != "new hash" || value.AuthVersion != 1 {
		t.Errorf("account after reset = %+v, %v; want the new hash and auth version 1", value, err)
	}
}
