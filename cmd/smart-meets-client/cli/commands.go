package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"time"
	"uuid"

	"github.com/olekukonko/tablewriter"
	"golang.org/x/term"

	"github.com/nikimonax/go-smart-meets/internal/domain"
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

	userID, err := ctx.User().Register(ctx, cmd.Username, password)

	if err != nil {
		return err
	}

	fmt.Println(userID)

	return nil
}

type Load struct {
	Path string `arg:"" type:"existingfile" help:"audio file to process"`
}

func (cmd *Load) Run(ctx *Context) (err error) {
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

	meetingID, err := ctx.Meeting().UploadAudio(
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

func (cmd *List) Run(ctx *Context) error {
	meetings, err := ctx.Meeting().List(ctx)

	if err != nil {
		return err
	}

	table := tablewriter.NewWriter(os.Stdout)

	table.Header([]string{"ID", "Name", "Created At"})

	for _, meeting := range meetings {
		table.Append([]string{
			meeting.ID.String(),
			meeting.Name,
			meeting.CreatedAt.Format(time.RFC3339),
		})
	}

	table.Render()

	return nil
}

type Status struct {
	ID string `arg:"" help:"meeting ID"`
}

func (cmd *Status) Run(ctx *Context) error {
	meetingID, err := uuid.Parse(cmd.ID)

	if err != nil {
		return err
	}

	status, err := ctx.Meeting().Status(ctx, meetingID)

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

type Get struct {
	ID   string `arg:"" help:"meeting ID"`
	Kind string `       help:"attachment kind" default:"transcription" enum:"transcription,summary"`
}

func (cmd *Get) Run(ctx *Context) (err error) {
	meetingID, err := uuid.Parse(cmd.ID)

	if err != nil {
		return err
	}

	metadata, reader, err := ctx.Meeting().GetAttachment(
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

// Find struct {
// 	ID    string `arg:"" help:"meeting ID"`
// 	Query string `arg:"" help:"keyword to search"`
// } `cmd:"" help:"search keyword over transcribed audio"`

//	Chat struct {
//		ID   string `arg:"" help:"meeting ID"`
//		Text string `arg:"" help:"prompt for an LLM"`
//	} `cmd:"" help:"ask a question about the meeting"`
