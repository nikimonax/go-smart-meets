package main

import (
	"log"
	"os"

	"github.com/alecthomas/kong"
	"github.com/joho/godotenv"

	"github.com/nikimonax/go-smart-meets/internal/server"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

var options struct {
	Config string `short:"c" env:"SMART_MEETS_CONFIG" default:"config.yaml" type:"existingfile" help:"config file path"`
	// TODO: migrate command
	// TODO: version command
}

func main() {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		log.Fatalf("failed load env: %v\n", err)
	}

	kctx := kong.Parse(
		&options,
		kong.UsageOnError(),
	)

	cfg, err := config.LoadConfig(options.Config)

	if err != nil {
		kctx.FatalIfErrorf(err)
	}

	app := server.New(cfg)

	if err := app.Err(); err != nil {
		kctx.FatalIfErrorf(err)
	}

	app.Run()
}
