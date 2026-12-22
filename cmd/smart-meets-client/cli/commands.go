package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
		return err
	}

	if password == "" {
		return errors.New("password is empty")
	}

	userID, err := c.User().Register(ctx, cmd.Username, password)

	if err != nil {
		return err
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
		return err
	}

	if password == "" {
		return errors.New("password is empty")
	}

	tokens, err := c.User().Login(ctx, cmd.Username, password)

	if err != nil {
		return err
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

		return err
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
		return err
	}

	defer func() { err = errors.Join(err, file.Close()) }()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return err
	}

	checksum := hex.EncodeToString(hasher.Sum(nil))

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}

	meetingID, err := c.Meeting().UploadAudio(
		ctx,
		mimeType,
		file,
		&checksum,
	)

	if err != nil {
		return err
	}

	fmt.Println(meetingID)

	return nil
}

type List struct{}

func (cmd *List) Run(ctx context.Context, c *client.Client) error {
	meetings, err := c.Meeting().List(ctx)

	if err != nil {
		return err
	}

	return printMeetings(meetings)
}

type Status struct {
	ID string `arg:"" help:"meeting ID"`
}

func (cmd *Status) Run(ctx context.Context, c *client.Client) error {
	meetingID, err := uuid.Parse(cmd.ID)

	if err != nil {
		return err
	}

	status, err := c.Meeting().Status(ctx, meetingID)

	if err != nil {
		return err
	}

	content, err := json.MarshalIndent(status, "", "  ")

	if err != nil {
		return err
	}

	fmt.Println(string(content))

	return nil
}

type Retry struct {
	ID string `arg:"" help:"meeting ID"`
}

func (cmd *Retry) Run(ctx context.Context, c *client.Client) error {
	meetingID, err := uuid.Parse(cmd.ID)

	if err != nil {
		return err
	}

	if err := c.Meeting().Retry(ctx, meetingID); err != nil {
		return err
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
		return err
	}

	if err := c.Meeting().Delete(ctx, meetingID); err != nil {
		return err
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
		return err
	}

	metadata, reader, err := c.Meeting().GetAttachment(
		ctx,
		meetingID,
		domain.AttachmentKind(cmd.Kind),
	)

	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, reader.Close()) }()

	fmt.Fprintf(os.Stderr, "content-type: %s\n", metadata.ContentType)

	if _, err := io.Copy(os.Stdout, reader); err != nil {
		return err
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
		return err
	}

	matches, err := c.Meeting().Find(
		ctx,
		meetingID,
		domain.AttachmentKind(cmd.Kind),
		cmd.Query,
	)

	if err != nil {
		return err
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
		return err
	}

	answer, err := c.Meeting().Chat(ctx, meetingID, cmd.Question)

	if err != nil {
		return err
	}

	fmt.Println(answer)

	return nil
}
