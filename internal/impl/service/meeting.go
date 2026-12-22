package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/domain"

	meetingv1 "github.com/nikimonax/go-smart-meets/internal/impl/service/generated/meeting/v1"
)

type MeetingService struct {
	meetingv1.UnimplementedMeetingServiceServer

	upload      *usecase.CreateMeetingUseCase
	status      *usecase.GetMeetingStatusUseCase
	retry       *usecase.RetryMeetingUseCase
	deletion    *usecase.DeleteMeetingUseCase
	list        *usecase.ListMeetingsUseCase
	attachments *usecase.GetMeetingAttachmentUseCase
	find        *usecase.FindMeetingAttachmentUseCase
	chat        *usecase.ChatMeetingUseCase
}

// UploadAudio implements [meetingv1.MeetingServiceServer].
func (service *MeetingService) UploadAudio(
	stream grpc.ClientStreamingServer[
		meetingv1.UploadAudioRequest,
		meetingv1.UploadAudioResponse,
	],
) error {
	firstReq, err := stream.Recv()

	if err != nil {
		if errors.Is(err, io.EOF) {
			return status.Error(codes.InvalidArgument, "stream closed before metadata was sent")
		}
		return err
	}

	if !firstReq.HasMetadata() {
		return status.Error(codes.InvalidArgument, "first message must contain file metadata")
	}

	metadata := firstReq.GetMetadata()

	if !domain.IsSupportedAudioContentType(metadata.GetMimeType()) {
		return status.Errorf(
			codes.InvalidArgument,
			"unsupported audio content type %q",
			metadata.GetMimeType(),
		)
	}

	userID, err := UserIDFromContext(stream.Context())

	if err != nil {
		return mapUseCaseError(err)
	}

	checksum, err := checksumSHA256FromMetadata(metadata)

	if err != nil {
		return err
	}

	res, err := service.upload.Execute(stream.Context(), dto.CreateMeeting{
		UserID:              userID,
		AudioContentStream:  &uploadStreamReader{stream: stream},
		AudioContentType:    metadata.GetMimeType(),
		AudioChecksumSHA256: checksum,
	})

	if err != nil {
		return mapUseCaseError(err)
	}

	return stream.SendAndClose(meetingv1.UploadAudioResponse_builder{
		MeetingId: res.MeetingID.String(),
	}.Build())
}

func (service *MeetingService) GetMeetingAttachment(
	req *meetingv1.GetMeetingAttachmentRequest,
	stream grpc.ServerStreamingServer[meetingv1.GetMeetingAttachmentResponse],
) error {
	meetingID, err := uuid.Parse(req.GetMeetingId())

	if err != nil {
		return status.Error(codes.InvalidArgument, "invalid meeting id")
	}

	kind := domain.AttachmentKind(req.GetKind())

	switch kind {
	case domain.AttachmentKindTranscription, domain.AttachmentKindSummary:
	default:
		return status.Errorf(
			codes.InvalidArgument,
			"invalid file kind '%s'", req.GetKind(),
		)
	}

	userID, err := UserIDFromContext(stream.Context())

	if err != nil {
		return mapUseCaseError(err)
	}

	result, err := service.attachments.Execute(stream.Context(), dto.GetMeetingAttachment{
		UserID:    userID,
		MeetingID: meetingID,
		Kind:      kind,
	})

	if err != nil {
		return mapUseCaseError(err)
	}

	defer func() { _ = result.ContentStream.Close() }()

	checksum := result.Metadata.SHA256

	if err := stream.Send(meetingv1.GetMeetingAttachmentResponse_builder{
		Metadata: meetingv1.FileMetadata_builder{
			MimeType:       result.Metadata.ContentType,
			ChecksumSha256: &checksum,
		}.Build(),
	}.Build()); err != nil {
		return err
	}

	chunk := make([]byte, 32*1024)

	for {
		n, err := result.ContentStream.Read(chunk)

		if n > 0 {
			if sendErr := stream.Send(meetingv1.GetMeetingAttachmentResponse_builder{
				Chunk: chunk[:n],
			}.Build()); sendErr != nil {
				return sendErr
			}
		}

		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// FindMeetingAttachment implements [meetingv1.MeetingServiceServer].
func (service *MeetingService) FindMeetingAttachment(
	req *meetingv1.FindMeetingAttachmentRequest,
	stream grpc.ServerStreamingServer[meetingv1.FindMeetingAttachmentResponse],
) error {
	meetingID, err := uuid.Parse(req.GetMeetingId())

	if err != nil {
		return status.Error(codes.InvalidArgument, "invalid meeting id")
	}

	kind := domain.AttachmentKind(req.GetKind())

	switch kind {
	case domain.AttachmentKindTranscription, domain.AttachmentKindSummary:
	default:
		return status.Errorf(
			codes.InvalidArgument,
			"invalid file kind '%s'", req.GetKind(),
		)
	}

	if req.GetQuery() == "" {
		return status.Error(codes.InvalidArgument, "query is empty")
	}

	userID, err := UserIDFromContext(stream.Context())

	if err != nil {
		return mapUseCaseError(err)
	}

	matches, err := service.find.Execute(stream.Context(), dto.FindMeetingAttachment{
		UserID:    userID,
		MeetingID: meetingID,
		Kind:      kind,
		Query:     req.GetQuery(),
	})

	if err != nil {
		return mapUseCaseError(err)
	}

	for _, match := range matches {
		spans := make([]*meetingv1.Span, 0, len(match.Spans))

		for _, span := range match.Spans {
			spans = append(spans, meetingv1.Span_builder{
				Start: int32(span.Start),
				End:   int32(span.End),
			}.Build())
		}

		if err := stream.Send(meetingv1.FindMeetingAttachmentResponse_builder{
			Match: meetingv1.Match_builder{
				LineNumber: int32(match.LineNumber),
				Snippet:    match.Snippet,
				Score:      float32(match.Score),
				Spans:      spans,
			}.Build(),
		}.Build()); err != nil {
			return err
		}
	}

	return nil
}

// GetMeetingStatus implements [meetingv1.MeetingServiceServer].
func (service *MeetingService) GetMeetingStatus(
	ctx context.Context,
	req *meetingv1.GetMeetingStatusRequest,
) (*meetingv1.GetMeetingStatusResponse, error) {
	meetingID, err := uuid.Parse(req.GetMeetingId())

	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid meeting id")
	}

	userID, err := UserIDFromContext(ctx)

	if err != nil {
		return nil, mapUseCaseError(err)
	}

	stats, err := service.status.Execute(ctx, dto.GetMeetingStatus{
		UserID:    userID,
		MeetingID: meetingID,
	})

	if err != nil {
		return nil, mapUseCaseError(err)
	}

	return meetingv1.GetMeetingStatusResponse_builder{
		State:     stats.State.String(),
		Step:      stats.Step.String(),
		Attempt:   int32(stats.Attempt),
		LastError: stats.LastError,
	}.Build(), nil
}

// RetryMeeting implements [meetingv1.MeetingServiceServer].
func (service *MeetingService) RetryMeeting(
	ctx context.Context,
	req *meetingv1.RetryMeetingRequest,
) (*meetingv1.RetryMeetingResponse, error) {
	meetingID, err := uuid.Parse(req.GetMeetingId())

	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid meeting id")
	}

	userID, err := UserIDFromContext(ctx)

	if err != nil {
		return nil, mapUseCaseError(err)
	}

	if err := service.retry.Execute(ctx, dto.RetryMeeting{
		UserID:    userID,
		MeetingID: meetingID,
	}); err != nil {
		return nil, mapUseCaseError(err)
	}

	return meetingv1.RetryMeetingResponse_builder{}.Build(), nil
}

// DeleteMeeting implements [meetingv1.MeetingServiceServer].
func (service *MeetingService) DeleteMeeting(
	ctx context.Context,
	req *meetingv1.DeleteMeetingRequest,
) (*meetingv1.DeleteMeetingResponse, error) {
	meetingID, err := uuid.Parse(req.GetMeetingId())

	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid meeting id")
	}

	userID, err := UserIDFromContext(ctx)

	if err != nil {
		return nil, mapUseCaseError(err)
	}

	if err := service.deletion.Execute(ctx, dto.DeleteMeeting{
		UserID:    userID,
		MeetingID: meetingID,
	}); err != nil {
		return nil, mapUseCaseError(err)
	}

	return meetingv1.DeleteMeetingResponse_builder{}.Build(), nil
}

// ListMeetings implements [meetingv1.MeetingServiceServer].
func (service *MeetingService) ListMeetings(
	ctx context.Context,
	_ *meetingv1.ListMeetingsRequest,
) (*meetingv1.ListMeetingsResponse, error) {
	userID, err := UserIDFromContext(ctx)

	if err != nil {
		return nil, mapUseCaseError(err)
	}

	infos, err := service.list.Execute(ctx, dto.ListMeetings{
		UserID: userID,
	})

	if err != nil {
		return nil, mapUseCaseError(err)
	}

	meetings := make([]*meetingv1.MeetingInfo, 0, len(infos))

	for _, info := range infos {
		meetings = append(meetings, meetingv1.MeetingInfo_builder{
			MeetingId: info.ID.String(),
			Name:      info.Name,
			CreatedBy: info.CreatedBy.String(),
			CreatedAt: timestamppb.New(info.CreatedAt),
		}.Build())
	}

	return meetingv1.ListMeetingsResponse_builder{
		Meetings: meetings,
	}.Build(), nil
}

// Chat implements [meetingv1.MeetingServiceServer].
func (service *MeetingService) Chat(
	ctx context.Context,
	req *meetingv1.ChatRequest,
) (*meetingv1.ChatResponse, error) {
	meetingID, err := uuid.Parse(req.GetMeetingId())

	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid meeting id")
	}

	userID, err := UserIDFromContext(ctx)

	if err != nil {
		return nil, mapUseCaseError(err)
	}

	result, err := service.chat.Execute(ctx, dto.ChatMeeting{
		UserID:    userID,
		MeetingID: meetingID,
		Question:  req.GetQuestion(),
	})

	if err != nil {
		return nil, mapUseCaseError(err)
	}

	return meetingv1.ChatResponse_builder{
		Answer: result.Answer,
	}.Build(), nil
}

func (service *MeetingService) AttachTo(registrar grpc.ServiceRegistrar) {
	meetingv1.RegisterMeetingServiceServer(registrar, service)
}

var _ meetingv1.MeetingServiceServer = (*MeetingService)(nil)

func NewMeetingService(
	upload *usecase.CreateMeetingUseCase,
	status *usecase.GetMeetingStatusUseCase,
	retry *usecase.RetryMeetingUseCase,
	deletion *usecase.DeleteMeetingUseCase,
	list *usecase.ListMeetingsUseCase,
	attachments *usecase.GetMeetingAttachmentUseCase,
	find *usecase.FindMeetingAttachmentUseCase,
	chat *usecase.ChatMeetingUseCase,
) *MeetingService {
	return &MeetingService{
		upload:      upload,
		status:      status,
		retry:       retry,
		deletion:    deletion,
		list:        list,
		attachments: attachments,
		find:        find,
		chat:        chat,
	}
}

// checksumSHA256FromMetadata extracts the optional client-provided
// sha256 checksum from the file metadata. It returns nil when the
// checksum was not provided, otherwise a validated, lowercased
// hex-encoded digest.
func checksumSHA256FromMetadata(metadata *meetingv1.FileMetadata) (*string, error) {
	if !metadata.HasChecksumSha256() {
		return nil, nil
	}

	checksum := strings.ToLower(metadata.GetChecksumSha256())

	if len(checksum) != sha256.Size*2 {
		return nil, status.Error(
			codes.InvalidArgument,
			"checksum_sha256 must be a 64-character hex string",
		)
	}

	if _, err := hex.DecodeString(checksum); err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"checksum_sha256 must be a 64-character hex string",
		)
	}

	return &checksum, nil
}

type MeetingClient struct {
	service meetingv1.MeetingServiceClient
}

func (client *MeetingClient) UploadAudio(
	ctx context.Context,
	audioContentType string,
	audioContentStream io.Reader,
	checksumSha256 *string,
) (domain.MeetingID, error) {
	stream, err := client.service.UploadAudio(ctx)

	if err != nil {
		return uuid.Nil(), err
	}

	firstReq := meetingv1.UploadAudioRequest_builder{
		Metadata: meetingv1.FileMetadata_builder{
			MimeType:       audioContentType,
			FileName:       nil,
			ChecksumSha256: checksumSha256,
		}.Build(),
	}.Build()

	if err := stream.Send(firstReq); err != nil {
		return uuid.Nil(), err
	}

	reader := &uploadStreamWriter{stream: stream}

	if _, err := io.Copy(reader, audioContentStream); err != nil {
		return uuid.Nil(), err
	}

	resp, err := stream.CloseAndRecv()

	if err != nil {
		return uuid.Nil(), err
	}

	return uuid.Parse(resp.GetMeetingId())
}

func (client *MeetingClient) GetAttachment(
	ctx context.Context,
	meetingID domain.MeetingID,
	kind domain.AttachmentKind,
) (domain.ObjectMetadata, io.ReadCloser, error) {
	stream, err := client.service.GetMeetingAttachment(
		ctx,
		meetingv1.GetMeetingAttachmentRequest_builder{
			MeetingId: meetingID.String(),
			Kind:      string(kind),
		}.Build(),
	)

	if err != nil {
		return domain.ObjectMetadata{}, nil, err
	}

	first, err := stream.Recv()

	if err != nil {
		return domain.ObjectMetadata{}, nil, err
	}

	if !first.HasMetadata() {
		return domain.ObjectMetadata{}, nil, errors.New("stream closed before metadata was sent")
	}

	metadata := first.GetMetadata()

	reader := &getFileStreamReader{stream: stream}

	return domain.ObjectMetadata{
		ContentType: metadata.GetMimeType(),
		SHA256:      metadata.GetChecksumSha256(),
	}, reader, nil
}

type getFileStreamReader struct {
	stream grpc.ServerStreamingClient[meetingv1.GetMeetingAttachmentResponse]
	chunk  []byte
}

func (reader *getFileStreamReader) Read(p []byte) (int, error) {
	if len(reader.chunk) == 0 {
		resp, err := reader.stream.Recv()

		if err != nil {
			return 0, err
		}

		reader.chunk = resp.GetChunk()
	}

	n := copy(p, reader.chunk)
	reader.chunk = reader.chunk[n:]

	return n, nil
}

func (reader *getFileStreamReader) Close() error {
	return reader.stream.CloseSend()
}

func (client *MeetingClient) Find(
	ctx context.Context,
	meetingID domain.MeetingID,
	kind domain.AttachmentKind,
	query string,
) ([]dto.Match, error) {
	stream, err := client.service.FindMeetingAttachment(
		ctx,
		meetingv1.FindMeetingAttachmentRequest_builder{
			MeetingId: meetingID.String(),
			Kind:      string(kind),
			Query:     query,
		}.Build(),
	)

	if err != nil {
		return nil, err
	}

	var matches []dto.Match

	for {
		resp, err := stream.Recv()

		if err != nil {
			if errors.Is(err, io.EOF) {
				return matches, nil
			}
			return nil, err
		}

		match := resp.GetMatch()

		spans := make([]dto.Span, 0, len(match.GetSpans()))

		for _, span := range match.GetSpans() {
			spans = append(spans, dto.Span{
				Start: int(span.GetStart()),
				End:   int(span.GetEnd()),
			})
		}

		matches = append(matches, dto.Match{
			LineNumber: int(match.GetLineNumber()),
			Snippet:    match.GetSnippet(),
			Score:      float64(match.GetScore()),
			Spans:      spans,
		})
	}
}

func (client *MeetingClient) Status(
	ctx context.Context,
	meetingID domain.MeetingID,
) (domain.MeetingStatus, error) {
	resp, err := client.service.GetMeetingStatus(ctx, meetingv1.GetMeetingStatusRequest_builder{
		MeetingId: meetingID.String(),
	}.Build())

	if err != nil {
		return domain.MeetingStatus{}, err
	}

	return domain.MeetingStatus{
		State:     domain.MeetingState(resp.GetState()),
		Step:      domain.MeetingProcessStep(resp.GetStep()),
		Attempt:   int16(resp.GetAttempt()),
		LastError: resp.GetLastError(),
	}, nil
}

func (client *MeetingClient) Retry(
	ctx context.Context,
	meetingID domain.MeetingID,
) error {
	_, err := client.service.RetryMeeting(ctx, meetingv1.RetryMeetingRequest_builder{
		MeetingId: meetingID.String(),
	}.Build())

	return err
}

func (client *MeetingClient) Delete(
	ctx context.Context,
	meetingID domain.MeetingID,
) error {
	_, err := client.service.DeleteMeeting(ctx, meetingv1.DeleteMeetingRequest_builder{
		MeetingId: meetingID.String(),
	}.Build())

	return err
}

func (client *MeetingClient) List(
	ctx context.Context,
) ([]*domain.MeetingInfo, error) {
	resp, err := client.service.ListMeetings(ctx, meetingv1.ListMeetingsRequest_builder{}.Build())

	if err != nil {
		return nil, err
	}

	infos := make([]*domain.MeetingInfo, 0, len(resp.GetMeetings()))

	for _, meeting := range resp.GetMeetings() {
		meetingID, err := uuid.Parse(meeting.GetMeetingId())

		if err != nil {
			return nil, err
		}

		userID, err := uuid.Parse(meeting.GetCreatedBy())

		if err != nil {
			return nil, err
		}

		infos = append(infos, &domain.MeetingInfo{
			ID:        meetingID,
			Name:      meeting.GetName(),
			CreatedBy: userID,
			CreatedAt: meeting.GetCreatedAt().AsTime(),
		})
	}

	return infos, nil
}

func (client *MeetingClient) Chat(
	ctx context.Context,
	meetingID domain.MeetingID,
	question string,
) (string, error) {
	resp, err := client.service.Chat(ctx, meetingv1.ChatRequest_builder{
		MeetingId: meetingID.String(),
		Question:  question,
	}.Build())

	if err != nil {
		return "", err
	}

	return resp.GetAnswer(), nil
}

func NewMeetingClient(cc grpc.ClientConnInterface) *MeetingClient {
	return &MeetingClient{service: meetingv1.NewMeetingServiceClient(cc)}
}
