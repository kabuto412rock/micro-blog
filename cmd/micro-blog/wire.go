//go:build wireinject
// +build wireinject

package main

import (
	"github.com/google/wire"
	"github.com/kabuto412rock/microblog/internal"
	"github.com/kabuto412rock/microblog/internal/account"
	"github.com/kabuto412rock/microblog/internal/article"
	"github.com/kabuto412rock/microblog/internal/config"
	"github.com/kabuto412rock/microblog/internal/controller"
	"github.com/kabuto412rock/microblog/internal/mailer"
	"github.com/kabuto412rock/microblog/internal/model"
)

func InitalizeServer() (*internal.Server, error) {

	wire.Build(
		config.ReadConfig,
		model.New,
		model.NewArticleRepository,
		wire.Bind(new(article.Repository), new(*model.ArticleRepository)),
		article.NewService,
		model.NewAccountRepository,
		wire.Bind(new(account.Repository), new(*model.AccountRepository)),
		mailer.NewSMTP,
		wire.Bind(new(account.Mailer), new(*mailer.SMTP)),
		accountOptions,
		account.NewService,
		controller.NewEnv,
		internal.NewServer,
	)
	return &internal.Server{}, nil
}
