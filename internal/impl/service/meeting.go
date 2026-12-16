package service

import (
	"context"
	"errors"
	"io"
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

	upload *usecase.CreateMeetingUseCase
	status *usecase.GetMeetingStatusUseCase
	list   *usecase.ListMeetingsUseCase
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

	res, err := service.upload.Execute(stream.Context(), dto.CreateMeeting{
		UserID:             uuid.Nil(), // TODO: take from middleware
		AudioContentStream: &uploadStreamReader{stream: stream},
		AudioContentType:   metadata.GetMimeType(),
	})

	if err != nil {
		return err
	}

	return stream.SendAndClose(meetingv1.UploadAudioResponse_builder{
		MeetingId: res.MeetingID.String(),
	}.Build())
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

	stats, err := service.status.Execute(ctx, dto.GetMeetingStatus{MeetingID: meetingID})

	if err != nil {
		return nil, err
	}

	return meetingv1.GetMeetingStatusResponse_builder{
		State:     stats.State.String(),
		Step:      stats.Step.String(),
		Attempt:   int32(stats.Attempt),
		LastError: stats.LastError,
	}.Build(), nil
}

// ListMeetings implements [meetingv1.MeetingServiceServer].
func (service *MeetingService) ListMeetings(
	ctx context.Context,
	req *meetingv1.ListMeetingsRequest,
) (*meetingv1.ListMeetingsResponse, error) {
	infos, err := service.list.Execute(ctx, dto.ListMeetings{
		UserID: uuid.Nil(), // TODO: take from middleware
	})

	if err != nil {
		return nil, err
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

func (service *MeetingService) AttachTo(registrar grpc.ServiceRegistrar) {
	meetingv1.RegisterMeetingServiceServer(registrar, service)
}

var _ meetingv1.MeetingServiceServer = (*MeetingService)(nil)

func NewMeetingService(
	upload *usecase.CreateMeetingUseCase,
	status *usecase.GetMeetingStatusUseCase,
	list *usecase.ListMeetingsUseCase,
) *MeetingService {
	return &MeetingService{
		upload: upload,
		status: status,
		list:   list,
	}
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

func NewMeetingClient(cc grpc.ClientConnInterface) *MeetingClient {
	return &MeetingClient{service: meetingv1.NewMeetingServiceClient(cc)}
}
