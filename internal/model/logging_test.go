package model

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/kabuto412rock/microblog/internal/account"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// failingConn 讓每個 SQL 都失敗，不需要真的資料庫
type failingConn struct{ err error }

func (c failingConn) PrepareContext(context.Context, string) (*sql.Stmt, error) { return nil, c.err }
func (c failingConn) ExecContext(context.Context, string, ...interface{}) (sql.Result, error) {
	return nil, c.err
}
func (c failingConn) QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error) {
	return nil, c.err
}
func (c failingConn) QueryRowContext(context.Context, string, ...interface{}) *sql.Row { return nil }

func TestDatabaseLogOmitsValues(t *testing.T) {
	ctx := context.Background()
	registration := account.Registration{
		UserID: "secret-user", Name: "secret-name", Email: "secret@example.com",
		PasswordHash: "secret-password-hash", TokenHash: "secret-token-hash", ExpiresAt: time.Now(),
	}
	duplicate := &mysqlDriver.MySQLError{Number: 1062, Message: "Duplicate entry 'secret@example.com' for key 'users.idx_users_email'"}
	for _, test := range []struct {
		name, statement string
		err, want       error
		run             func(*AccountRepository) error
	}{
		{"duplicate registration", "INSERT INTO `users`", duplicate, account.ErrDuplicate, func(r *AccountRepository) error {
			return r.CreatePending(ctx, registration)
		}},
		{"duplicate email binding", "UPDATE `users`", duplicate, account.ErrDuplicate, func(r *AccountRepository) error {
			_, err := r.VerifyPendingEmail(ctx, "secret-token-hash", time.Now())
			return err
		}},
		{"failed password reset", "UPDATE `users`", errors.New("connection lost"), nil, func(r *AccountRepository) error {
			_, err := r.CompletePasswordReset(ctx, "secret-token-hash", "secret-password-hash", time.Now())
			return err
		}},
		{"failed lookup", "SELECT * FROM `users`", errors.New("connection lost"), nil, func(r *AccountRepository) error {
			_, err := r.Get(ctx, "secret-user")
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			db, err := gorm.Open(mysql.New(mysql.Config{Conn: failingConn{test.err}, SkipInitializeWithVersion: true}), gormConfig(log.New(&output, "", 0)))
			if err != nil {
				t.Fatal(err)
			}
			err = test.run(NewAccountRepository(&MyDB{db}))
			if err == nil || test.want != nil && !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
			if strings.Contains(output.String(), "secret") {
				t.Errorf("log exposes stored values:\n%s", output.String())
			}
			// 仍要看得出是哪個操作失敗
			if !strings.Contains(output.String(), test.statement) {
				t.Errorf("log does not show the failed statement:\n%s", output.String())
			}
		})
	}
}
