package main

import (
	"strings"

	"github.com/kabuto412rock/microblog/internal/account"
	"github.com/kabuto412rock/microblog/internal/config"
)

func accountOptions(settings *config.Config) account.Options {
	return account.Options{
		BaseURL:    settings.Email.BaseURL,
		Production: strings.EqualFold(settings.Email.Environment, "production"),

		RegistrationClosed: settings.Security.RegistrationClosed,
	}
}
