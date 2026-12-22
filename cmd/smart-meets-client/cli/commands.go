package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"uuid"

	"github.com/nikimonax/go-smart-meets/internal/client"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/service"
)

type Register struct {
	Username string `arg:"" help:"username for registration"`
}

func (cmd *Register) Run(ctx context.Context, c *client.Client) error {
	password, err := readPassword("Enter new user password: ")

	if err != nil {
		return fmt.Errorf("read password: %w", err)
	}

	if password == "" {
		return errors.New("password is empty")
	}

	userID, err := c.User().Register(ctx, cmd.Username, password)

	if err != nil {
		return fmt.Errorf("register user: %w", err)
	}

	fmt.Println(userID)

	return nil
}

type Login struct {
	Username string `arg:"" help:"username to login as"`
}

func (cmd *Login) Run(ctx context.Context, c *client.Client) error {
	password, err := readPassword("Enter password: ")

	if err != nil {
		return fmt.Errorf("read password: %w", err)
	}

	if password == "" {
		return errors.New("password is empty")
	}

	tokens, err := c.User().Login(ctx, cmd.Username, password)

	if err != nil {
		return fmt.Errorf("login: %w", err)
	}

	if err := c.Tokens().Save(
		cmd.Username,
		tokens.AccessToken,
		tokens.RefreshToken,
	); err != nil {
		return fmt.Errorf("save tokens to keyring: %w", err)
	}

	fmt.Printf("logged in as %s\n", cmd.Username)

	return nil
}

type Logout struct{}

func (cmd *Logout) Run(ctx context.Context, c *client.Client) error {
	tokens, err := c.Tokens().Load()

	if err != nil {
		if errors.Is(err, service.ErrNotLoggedIn) {
			return errors.New("not logged in")
		}

		return fmt.Errorf("load tokens from keyring: %w", err)
	}

	if err := c.User().Logout(ctx, tokens.RefreshToken); err != nil {
		fmt.Fprintf(os.Stderr, "warning: revoke refresh token: %v\n", err)
	}

	if err := c.Tokens().Delete(); err != nil {
		return fmt.Errorf("delete tokens from keyring: %w", err)
	}

	fmt.Println("logged out")

	return nil
}

type Load struct {
	Path string `arg:"" type:"existingfile" help:"audio file to process"`
}

func (cmd *Load) Run(ctx context.Context, c *client.Client) (err error) {
	ext := filepath.Ext(cmd.Path)
	mimeType := mime.TypeByExtension(ext)

	if mimeType == "" {
		return fmt.Errorf("unknown file format '%s'", ext)
	}

	file, err := os.OpenFile(cmd.Path, os.O_RDONLY, 0)

	if err != nil {
		return fmt.Errorf("open file %s: %w", cmd.Path, err)
	}

	defer func() { err = errors.Join(err, file.Close()) }()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return fmt.Errorf("hash file: %w", err)
	}

	checksum := hex.EncodeToString(hasher.Sum(nil))

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("seek file: %w", err)
	}

	meetingID, err := c.Meeting().UploadAudio(
		ctx,
		mimeType,
		file,
		&checksum,
	)

	if err != nil {
		return fmt.Errorf("upload audio: %w", err)
	}

	fmt.Println(meetingID)

	return nil
}

type List struct{}

func (cmd *List) Run(ctx context.Context, c *client.Client) error {
	meetings, err := c.Meeting().List(ctx)

	if err != nil {
		return fmt.Errorf("list meetings: %w", err)
	}

	return printMeetings(meetings)
}

type Status struct {
	ID string `arg:"" help:"meeting ID"`
}

func (cmd *Status) Run(ctx context.Context, c *client.Client) error {
	meetingID, err := uuid.Parse(cmd.ID)

	if err != nil {
		return fmt.Errorf("parse meeting id %q: %w", cmd.ID, err)
	}

	status, err := c.Meeting().Status(ctx, meetingID)

	if err != nil {
		return fmt.Errorf("get meeting status: %w", err)
	}

	var content bytes.Buffer

	enc := jsontext.NewEncoder(&content, jsontext.WithIndent("  "))

	if err := json.MarshalEncode(enc, status); err != nil {
		return fmt.Errorf("encode meeting status: %w", err)
	}

	// the encoder terminates the top-level value with a newline itself
	fmt.Print(content.String())

	return nil
}

type Retry struct {
	ID string `arg:"" help:"meeting ID"`
}

func (cmd *Retry) Run(ctx context.Context, c *client.Client) error {
	meetingID, err := uuid.Parse(cmd.ID)

	if err != nil {
		return fmt.Errorf("parse meeting id %q: %w", cmd.ID, err)
	}

	if err := c.Meeting().Retry(ctx, meetingID); err != nil {
		return fmt.Errorf("retry meeting %s: %w", meetingID, err)
	}

	fmt.Printf("meeting %s processing retry scheduled\n", meetingID)

	return nil
}

type Delete struct {
	ID string `arg:"" help:"meeting ID"`
}

func (cmd *Delete) Run(ctx context.Context, c *client.Client) error {
	meetingID, err := uuid.Parse(cmd.ID)

	if err != nil {
		return fmt.Errorf("parse meeting id %q: %w", cmd.ID, err)
	}

	if err := c.Meeting().Delete(ctx, meetingID); err != nil {
		return fmt.Errorf("delete meeting %s: %w", meetingID, err)
	}

	fmt.Printf("meeting %s deleted\n", meetingID)

	return nil
}

type Get struct {
	ID   string `arg:"" help:"meeting ID"`
	Kind string `       help:"attachment kind" default:"transcription" enum:"transcription,summary"`
}

func (cmd *Get) Run(ctx context.Context, c *client.Client) (err error) {
	meetingID, err := uuid.Parse(cmd.ID)

	if err != nil {
		return fmt.Errorf("parse meeting id %q: %w", cmd.ID, err)
	}

	metadata, reader, err := c.Meeting().GetAttachment(
		ctx,
		meetingID,
		domain.AttachmentKind(cmd.Kind),
	)

	if err != nil {
		return fmt.Errorf("get meeting %s attachment: %w", meetingID, err)
	}

	defer func() { err = errors.Join(err, reader.Close()) }()

	fmt.Fprintf(os.Stderr, "content-type: %s\n", metadata.ContentType)

	if _, err := io.Copy(os.Stdout, reader); err != nil {
		return fmt.Errorf("copy attachment to stdout: %w", err)
	}

	fmt.Fprintln(os.Stderr)

	return nil
}

type Find struct {
	ID    string `arg:"" help:"meeting ID"`
	Query string `arg:"" help:"keyword to search"`
	Kind  string `       help:"attachment kind"   default:"transcription" enum:"transcription,summary"`
}

func (cmd *Find) Run(ctx context.Context, c *client.Client) error {
	meetingID, err := uuid.Parse(cmd.ID)

	if err != nil {
		return fmt.Errorf("parse meeting id %q: %w", cmd.ID, err)
	}

	matches, err := c.Meeting().Find(
		ctx,
		meetingID,
		domain.AttachmentKind(cmd.Kind),
		cmd.Query,
	)

	if err != nil {
		return fmt.Errorf("find in meeting %s attachment: %w", meetingID, err)
	}

	return printMatches(matches)
}

type Chat struct {
	ID       string `arg:"" help:"meeting ID"`
	Question string `arg:"" help:"question about the meeting"`
}

func (cmd *Chat) Run(ctx context.Context, c *client.Client) error {
	meetingID, err := uuid.Parse(cmd.ID)

	if err != nil {
		return fmt.Errorf("parse meeting id %q: %w", cmd.ID, err)
	}

	answer, err := c.Meeting().Chat(ctx, meetingID, cmd.Question)

	if err != nil {
		return fmt.Errorf("chat about meeting %s: %w", meetingID, err)
	}

	fmt.Println(answer)

	return nil
}
