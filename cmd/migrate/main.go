package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"exchange/internal/config"
)

const migrationsDir = "db/migrations"

func main() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: go run ./cmd/migrate [command] [args...]\n\n")
		fmt.Fprintf(os.Stderr, "Commands:\n")
		fmt.Fprintf(os.Stderr, "  up                   Migrate the DB to the most recent version available\n")
		fmt.Fprintf(os.Stderr, "  down                 Roll back the version by 1\n")
		fmt.Fprintf(os.Stderr, "  status               Dump the migration status for the current DB\n")
		fmt.Fprintf(os.Stderr, "  version              Print the current version of the database\n")
		fmt.Fprintf(os.Stderr, "  create [name] [sql]  Create new migration file\n")
	}

	flag.Parse()
	args := flag.Args()

	if len(args) == 0 {
		flag.Usage()
		os.Exit(1)
	}

	command := args[0]
	cmdArgs := args[1:]

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatalf("failed to set goose dialect: %v", err)
	}

	// Commands that don't need a DB connection
	if command == "create" {
		if len(cmdArgs) == 0 {
			log.Fatal("please provide a migration name, e.g.: go run ./cmd/migrate create add_users sql")
		}
		migrationType := "sql"
		if len(cmdArgs) > 1 {
			migrationType = cmdArgs[1]
		}
		if err := goose.Create(nil, migrationsDir, cmdArgs[0], migrationType); err != nil {
			log.Fatalf("failed to create migration: %v", err)
		}
		return
	}

	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to db for migration: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	if err := goose.RunContext(ctx, command, db, migrationsDir, cmdArgs...); err != nil {
		log.Fatalf("goose %s failed: %v", command, err)
	}
}
