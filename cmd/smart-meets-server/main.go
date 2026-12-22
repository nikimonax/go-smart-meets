package main

import (
	"fmt"
	"log"
	"os"

	"github.com/alecthomas/kong"
	"github.com/joho/godotenv"

	"github.com/nikimonax/go-smart-meets/internal/server"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
	"github.com/nikimonax/go-smart-meets/internal/shared/metainfo"
)

var options struct {
	Config string `short:"c" env:"SMART_MEETS_CONFIG" default:"server.config.yaml" type:"existingfile" help:"config file path"`

	Version kong.VersionFlag `help:"show version and exit"`
}

func main() {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		log.Fatalf("failed load env: %v\n", err)
	}

	kctx := kong.Parse(
		&options,
		kong.UsageOnError(),
		kong.Vars{"version": metainfo.Version()},
	)

	cfg, err := config.LoadConfig(options.Config)

	if err != nil {
		err = fmt.Errorf("failed load config %s: %w", options.Config, err)
		kctx.FatalIfErrorf(err)
	}

	app := server.New(cfg)

	if err := app.Err(); err != nil {
		kctx.FatalIfErrorf(err)
	}

	app.Run()
}
