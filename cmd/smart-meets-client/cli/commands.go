package cli

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/term"
)

type Register struct {
	Username string `arg:"" help:"username for registration"`
}

func (cmd *Register) Run(ctx *Context) error {
	fmt.Print("Enter new user password: ")

	passwordRaw, err := term.ReadPassword(int(os.Stdin.Fd()))

	fmt.Println() // new line

	if err != nil {
		return err
	}

	password := string(passwordRaw)

	if password == "" {
		return errors.New("password is empty")
	}

	return ctx.C.User().Register(ctx, cmd.Username, password)
}

// Load struct {
// 	Path string `arg:"" type:"existingfile" help:"audio file to process"`
// } `cmd:"" help:"load meeting audio file to the server"`

// List struct {
// } `cmd:"" help:"list all meetings"`

// Status struct {
// 	ID string `arg:"" help:"meeting ID"`
// } `cmd:"" help:"show current meeting process status"`

// Get struct {
// 	ID string `arg:"" help:"meeting ID"`
// } `cmd:"" help:"get audio transcription"`

// Find struct {
// 	ID    string `arg:"" help:"meeting ID"`
// 	Query string `arg:"" help:"keyword to search"`
// } `cmd:"" help:"search keyword over transcribed audio"`

//	Chat struct {
//		ID   string `arg:"" help:"meeting ID"`
//		Text string `arg:"" help:"prompt for an LLM"`
//	} `cmd:"" help:"ask a question about the meeting"`
