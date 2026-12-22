package cli

import (
	"fmt"

	"github.com/alecthomas/kong"

	"github.com/nikimonax/go-smart-meets/internal/client/config"
)

type Options struct {
	Config string `short:"c" type:"existingfile" help:"config file path"`

	Register Register `cmd:"" help:"register new user"`
	Login    Login    `cmd:"" help:"login and store tokens in the OS keyring"`
	Logout   Logout   `cmd:"" help:"revoke the refresh token and drop stored tokens"`
	Load     Load     `cmd:"" help:"load meeting audio file to the server"`
	Status   Status   `cmd:"" help:"show current meeting process status"`
	Retry    Retry    `cmd:"" help:"retry failed meeting processing"`
	Delete   Delete   `cmd:"" help:"delete meeting"`
	List     List     `cmd:"" help:"list all meetings"`
	Get      Get      `cmd:"" help:"get meeting attachment (transcription or summary)"`
	Find     Find     `cmd:"" help:"search keyword over meeting attachment"`
	Chat     Chat     `cmd:"" help:"ask a question about the meeting"`

	Version kong.VersionFlag `help:"show version and exit"`
}

func (opts *Options) LoadConfig() (cfg *config.Config, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("load client config: %w", err)
		}
	}()

	if opts.Config != "" {
		return config.LoadConfig(opts.Config)
	}

	filePath, err := config.DefaultConfigLocation()

	if err != nil {
		return nil, err
	}

	return config.EnsureConfig(filePath)
}
