package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/kabuto412rock/microblog/internal/account"
	"github.com/kabuto412rock/microblog/internal/config"
	"github.com/kabuto412rock/microblog/internal/mailer"
	"github.com/kabuto412rock/microblog/internal/model"
)

const usage = `usage:
  micro-blog                                    start the server
  micro-blog create-user <ID> <name> <email>    create a verified account; the password is read from standard input`

func runCommand(args []string, input io.Reader) error {
	if args[0] != "create-user" || len(args) != 4 {
		return errors.New(usage)
	}
	password, err := readPassword(input)
	if err != nil {
		return err
	}
	accounts, err := newAccountService()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := accounts.CreateVerified(ctx, args[1], args[2], args[3], password); err != nil {
		return fmt.Errorf("account was not created: %w", err)
	}
	fmt.Printf("created account %s\n", strings.TrimSpace(args[1]))
	return nil
}

// readPassword 讀取第一行。密碼不放在指令參數，避免出現在程序清單和指令紀錄。
func readPassword(input io.Reader) (string, error) {
	line, err := bufio.NewReader(io.LimitReader(input, 1024)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read password: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func newAccountService() (*account.Service, error) {
	settings, err := config.ReadConfig()
	if err != nil {
		return nil, err
	}
	db, err := model.New(settings)
	if err != nil {
		return nil, err
	}
	smtp, err := mailer.NewSMTP(settings)
	if err != nil {
		return nil, err
	}
	return account.NewService(model.NewAccountRepository(db), smtp, accountOptions(settings))
}
