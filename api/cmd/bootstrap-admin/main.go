package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/mailer"
	"foodshop/api/internal/migrations"
	"foodshop/api/internal/passwordtokens"
	"foodshop/api/internal/users"
)

const (
	exitSuccess  = 0
	exitUsage    = 2
	exitRefused  = 3
	exitDatabase = 4
	exitDelivery = 5
)

var (
	errBootstrapConfiguration  = errors.New("bootstrap configuration failure")
	errBootstrapInfrastructure = errors.New("bootstrap infrastructure failure")
)

type command struct {
	mode                       string
	email, firstName, lastName string
	adminID                    int64
	expectedEmail, newEmail    string
}

type commandExecutor func(context.Context, command) (users.BootstrapAdminResult, error)

func loadRuntimeEnvironment() error { return config.LoadDotEnvOptional() }

func main() {
	if err := loadRuntimeEnvironment(); err != nil {
		fmt.Fprintln(os.Stderr, "bootstrap-admin: configuration file unavailable")
		os.Exit(exitUsage)
	}
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr, execute))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer, executor commandExecutor) int {
	cmd, err := parseCommand(args)
	if err != nil {
		fmt.Fprintln(stderr, "bootstrap-admin: invalid arguments")
		return exitUsage
	}
	if getenv("FOODSHOP_ENV") != "production" {
		fmt.Fprintln(stderr, "bootstrap-admin: FOODSHOP_ENV must be production")
		return exitUsage
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := executor(ctx, cmd)
	if result.ID > 0 {
		operation := "recovered"
		if result.Created {
			operation = "created"
		}
		fmt.Fprintf(stdout, "bootstrap-admin: admin %s (id=%d, email=%s)\n", operation, result.ID, result.Email)
	}
	if err == nil {
		fmt.Fprintln(stdout, "bootstrap-admin: invitation sent")
		return exitSuccess
	}
	switch {
	case errors.Is(err, errBootstrapConfiguration):
		fmt.Fprintln(stderr, "bootstrap-admin: invalid production configuration")
		return exitUsage
	case errors.Is(err, users.ErrBootstrapInvalidInput):
		fmt.Fprintln(stderr, "bootstrap-admin: invalid administrator data")
		return exitUsage
	case errors.Is(err, users.ErrBootstrapRefused), errors.Is(err, users.ErrEmailAlreadyExists):
		fmt.Fprintln(stderr, "bootstrap-admin: refused by current administrator state")
		return exitRefused
	case errors.Is(err, users.ErrBootstrapCompensation):
		fmt.Fprintln(stderr, "bootstrap-admin: invitation delivery and token revocation failed")
		return exitDelivery
	case errors.Is(err, users.ErrBootstrapDelivery):
		fmt.Fprintln(stderr, "bootstrap-admin: invitation delivery failed; token revoked")
		return exitDelivery
	default:
		fmt.Fprintln(stderr, "bootstrap-admin: schema or database operation failed")
		return exitDatabase
	}
}

func parseCommand(args []string) (command, error) {
	if len(args) == 0 {
		return command{}, errors.New("missing subcommand")
	}
	switch args[0] {
	case "create":
		set := flag.NewFlagSet("create", flag.ContinueOnError)
		set.SetOutput(io.Discard)
		var cmd command
		cmd.mode = "create"
		set.StringVar(&cmd.email, "email", "", "administrator email")
		set.StringVar(&cmd.firstName, "first-name", "", "administrator first name")
		set.StringVar(&cmd.lastName, "last-name", "", "administrator last name")
		if err := set.Parse(args[1:]); err != nil || set.NArg() != 0 || cmd.email == "" || cmd.firstName == "" || cmd.lastName == "" {
			return command{}, errors.New("invalid create arguments")
		}
		return cmd, nil
	case "recover":
		set := flag.NewFlagSet("recover", flag.ContinueOnError)
		set.SetOutput(io.Discard)
		var cmd command
		cmd.mode = "recover"
		set.Int64Var(&cmd.adminID, "admin-id", 0, "administrator id")
		set.StringVar(&cmd.expectedEmail, "expected-email", "", "current administrator email")
		set.StringVar(&cmd.newEmail, "new-email", "", "replacement administrator email")
		if err := set.Parse(args[1:]); err != nil || set.NArg() != 0 || cmd.adminID <= 0 || cmd.expectedEmail == "" {
			return command{}, errors.New("invalid recover arguments")
		}
		return cmd, nil
	default:
		return command{}, errors.New("unknown subcommand")
	}
}

func execute(ctx context.Context, cmd command) (users.BootstrapAdminResult, error) {
	mailerConfig, err := config.LoadMailer()
	if err != nil {
		return users.BootstrapAdminResult{}, errBootstrapConfiguration
	}
	passwordMailer, err := mailer.NewSMTP(mailerConfig)
	if err != nil {
		return users.BootstrapAdminResult{}, errBootstrapConfiguration
	}
	connection, err := database.Connect(config.Load())
	if err != nil {
		return users.BootstrapAdminResult{}, errBootstrapInfrastructure
	}
	defer connection.Close(context.Background())
	if err := migrations.NewVerifier(connection, "migrations").Verify(ctx); err != nil {
		return users.BootstrapAdminResult{}, errBootstrapInfrastructure
	}
	repository := users.NewRepository(connection)
	service := users.NewBootstrapAdminService(repository, passwordtokens.GenerateSecret, passwordtokens.InvitationLifetime, passwordMailer, mailerConfig.PublicURL)
	if cmd.mode == "create" {
		return service.Create(ctx, users.BootstrapAdminCreateInput{Email: cmd.email, FirstName: cmd.firstName, LastName: cmd.lastName})
	}
	return service.Recover(ctx, users.BootstrapAdminRecoverInput{AdminID: cmd.adminID, ExpectedEmail: cmd.expectedEmail, NewEmail: cmd.newEmail})
}
