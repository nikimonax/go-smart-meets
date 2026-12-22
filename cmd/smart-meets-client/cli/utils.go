package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/olekukonko/tablewriter"
	"golang.org/x/term"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

func readPassword(prompt string) (string, error) {
	if term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprint(os.Stderr, prompt)

		password, err := term.ReadPassword(int(os.Stdin.Fd()))

		fmt.Fprintln(os.Stderr)

		if err != nil {
			return "", err
		}

		return string(password), nil
	}

	line, err := bufio.NewReader(os.Stdin).ReadString('\n')

	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}

	return strings.TrimRight(line, "\r\n"), nil
}

func stdoutColor() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}

	if os.Getenv("TERM") == "dumb" {
		return false
	}

	return term.IsTerminal(int(os.Stdout.Fd()))
}

func printMeetings(meetings []*domain.MeetingInfo) error {
	if term.IsTerminal(int(os.Stdout.Fd())) {
		return printMeetingsTable(meetings)
	}

	return printMeetingsTSV(meetings)
}

func printMeetingsTable(meetings []*domain.MeetingInfo) error {
	table := tablewriter.NewWriter(os.Stdout)

	table.Header([]string{"ID", "Name", "Created At"})

	for _, meeting := range meetings {
		if err := table.Append([]string{
			meeting.ID.String(),
			meeting.Name,
			meeting.CreatedAt.Format(time.RFC3339),
		}); err != nil {
			return err
		}
	}

	return table.Render()
}

func printMeetingsTSV(meetings []*domain.MeetingInfo) error {
	if _, err := fmt.Fprintln(os.Stdout, "ID\tName\tCreated At"); err != nil {
		return err
	}

	for _, meeting := range meetings {
		if _, err := fmt.Fprintf(os.Stdout, "%s\t%s\t%s\n",
			meeting.ID.String(),
			meeting.Name,
			meeting.CreatedAt.Format(time.RFC3339),
		); err != nil {
			return err
		}
	}

	return nil
}

func printMatches(matches []dto.Match) error {
	out := bufio.NewWriter(os.Stdout)

	color := stdoutColor()

	previous := 0

	for _, match := range matches {
		if previous != 0 && match.LineNumber != previous+1 {
			if _, err := fmt.Fprintln(out, "--"); err != nil {
				return err
			}
		}

		previous = match.LineNumber

		if _, err := fmt.Fprintf(out, "%d:", match.LineNumber); err != nil {
			return err
		}

		writeHighlighted(out, match, color)

		if _, err := fmt.Fprintln(out); err != nil {
			return err
		}
	}

	return out.Flush()
}

func writeHighlighted(out io.Writer, match dto.Match, color bool) {
	if !color || len(match.Spans) == 0 {
		fmt.Fprint(out, match.Snippet)
		return
	}

	cursor := 0

	for _, span := range match.Spans {
		if span.Start < cursor || span.End > len(match.Snippet) || span.Start > span.End {
			continue
		}

		fmt.Fprint(out, match.Snippet[cursor:span.Start])
		fmt.Fprintf(out, "\x1b[1m\x1b[31m%s\x1b[0m", match.Snippet[span.Start:span.End])

		cursor = span.End
	}

	fmt.Fprint(out, match.Snippet[cursor:])
}
