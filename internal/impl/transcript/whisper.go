package transcript

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/lib/httperr"
)

type WhisperClient struct {
	baseURL *url.URL
	http    *http.Client
}

func streamInferencePayload(
	mw *multipart.Writer,
	pw *io.PipeWriter,
	file io.Reader,
	errCh chan<- error,
) {
	var errs error

	defer func() {
		if errors.Is(errs, io.ErrClosedPipe) {
			errCh <- pw.CloseWithError(errs)
			return
		}

		if errs != nil {
			errCh <- errors.Join(errs, pw.CloseWithError(errs))
			return
		}

		errCh <- errors.Join(errs, mw.Close(), pw.Close())
	}()

	if err := mw.WriteField("response_format", "text"); err != nil {
		errs = err
		return
	}

	part, err := mw.CreateFormFile("file", "audio")

	if err != nil {
		errs = err
		return
	}

	if _, err := io.Copy(part, file); err != nil {
		errs = err
		return
	}
}

func (client *WhisperClient) Inference(
	ctx context.Context,
	file io.Reader,
) (_ io.ReadCloser, errs error) {
	errCh := make(chan error, 1)

	defer func() {
		errs = errors.Join(errs, <-errCh)
	}()

	pr, pw := io.Pipe()

	defer func() {
		errs = errors.Join(errs, pr.Close())
	}()

	mw := multipart.NewWriter(pw)

	go streamInferencePayload(mw, pw, file, errCh)

	path := client.baseURL.JoinPath("/inference").String()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, path, pr)

	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := client.http.Do(req)

	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, errors.Join(
			httperr.New(
				resp.StatusCode,
				httperr.WithStatus(resp.Status),
				httperr.WithBody(resp.Body),
			),
			resp.Body.Close(),
		)
	}

	return resp.Body, nil
}

func NewWhisperClient(baseURL *url.URL, client *http.Client) *WhisperClient {
	if client == nil {
		client = http.DefaultClient
	}

	return &WhisperClient{baseURL: baseURL, http: client}
}

type WhisperAdapter struct {
	whisper *WhisperClient
}

// Transcribe implements [interfaces.TranscriptionClient].
func (adapter *WhisperAdapter) Transcribe(
	ctx context.Context,
	audio io.Reader,
) (io.ReadCloser, error) {
	return adapter.whisper.Inference(ctx, audio)
}

var _ interfaces.TranscriptionClient = (*WhisperAdapter)(nil)

func NewWhisperAdapter(whisper *WhisperClient) *WhisperAdapter {
	return &WhisperAdapter{whisper: whisper}
}
