package main

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/alecthomas/kong"

	"github.com/nikimonax/go-smart-meets/cmd/smart-meets-client/cli"
	"github.com/nikimonax/go-smart-meets/internal/client"
	"github.com/nikimonax/go-smart-meets/internal/shared/metainfo"
)

func main() {
	var opts cli.Options

	kctx := kong.Parse(
		&opts,
		kong.UsageOnError(),
		kong.Vars{"version": metainfo.Version()},
	)

	cfg, err := opts.LoadConfig()

	if err != nil {
		kctx.FatalIfErrorf(err)
	}

	c, err := client.New(cfg)

	if err != nil {
		kctx.FatalIfErrorf(err)
	}

	defer func() { _ = c.Close() }()

	ctx, cancel := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT,
		syscall.SIGTERM,
	)

	defer cancel()

	kctx.BindTo(ctx, (*context.Context)(nil))
	kctx.Bind(c)

	if err := kctx.Run(); err != nil {
		kctx.FatalIfErrorf(err)
	}
}
