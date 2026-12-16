package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/zondaf12/daily-newspaper/internal/edition"
	"github.com/zondaf12/daily-newspaper/internal/env"
	"github.com/zondaf12/daily-newspaper/internal/seed"
	"github.com/zondaf12/daily-newspaper/internal/storage"
	"github.com/zondaf12/daily-newspaper/internal/store"
	"github.com/zondaf12/daily-newspaper/internal/web"

	_ "github.com/joho/godotenv/autoload"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}

	var err error
	switch command {
	case "serve":
		err = serve()
	case "migrate":
		err = runMigrations(os.Args[2:])
	case "seed":
		err = runSeed()
	case "setup":
		err = runSetup()
	case "edition":
		err = runEdition()
	default:
		err = fmt.Errorf("unknown command %q, want serve, migrate, setup, edition or seed", command)
	}

	if err != nil {
		slog.Error("command failed", "command", command, "err", err)
		os.Exit(1)
	}
}

func serve() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open()
	if err != nil {
		return err
	}
	defer db.Close()
	bucket, err := storage.Open()
	if err != nil {
		return err
	}
	server := &web.Server{
		Papers:        store.NewPapers(db),
		Sources:       store.NewSources(db),
		Interests:     store.NewInterests(db),
		Bucket:        bucket,
		AdminPassword: env.String("ADMIN_PASSWORD", ""),
	}
	handler, err := server.Routes()
	if err != nil {
		return err
	}
	return web.Serve(ctx, ":"+env.String("PORT", "8080"), handler)
}

// runMigrations handles "migrate up" (the default) and "migrate down N".
func runMigrations(args []string) error {
	db, err := store.OpenForMigrations()
	if err != nil {
		return err
	}
	defer db.Close()

	direction := "up"
	if len(args) > 0 {
		direction = args[0]
	}
	switch direction {
	case "up":
		return store.MigrateUp(db)
	case "down":
		steps := 1
		if len(args) > 1 {
			parsedSteps, err := strconv.Atoi(args[1])
			if err != nil || parsedSteps < 1 {
				return fmt.Errorf("migrate down wants a positive number of steps, got %q", args[1])
			}
			steps = parsedSteps
		}
		return store.MigrateDown(db, steps)
	default:
		return fmt.Errorf("unknown migrate direction %q, want up or down", direction)
	}
}

func runSeed() error {
	db, err := store.Open()
	if err != nil {
		return err
	}
	defer db.Close()
	return seed.Run(context.Background(), store.NewSources(db), store.NewInterests(db))
}

func runEdition() error {
	db, err := store.Open()
	if err != nil {
		return err
	}
	defer db.Close()
	bucket, err := storage.Open()
	if err != nil {
		return err
	}
	return edition.Make(context.Background(), edition.Dependencies{
		Papers:    store.NewPapers(db),
		Sources:   store.NewSources(db),
		Interests: store.NewInterests(db),
		Bucket:    bucket,
	})
}

// runSetup prepares a fresh or existing database; seeding only fills empty tables, so it is safe on every deploy.
func runSetup() error {
	if err := runMigrations([]string{"up"}); err != nil {
		return err
	}
	return runSeed()
}
