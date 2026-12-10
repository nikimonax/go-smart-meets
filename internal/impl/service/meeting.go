package service

import (
	"context"
	"errors"
	"io"
	"uuid"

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

func (service *MeetingService) AttachTo(registrar grpc.ServiceRegistrar) {
	meetingv1.RegisterMeetingServiceServer(registrar, service)
}

var _ meetingv1.MeetingServiceServer = (*MeetingService)(nil)

func NewMeetingService(
	upload *usecase.CreateMeetingUseCase,
) *MeetingService {
	return &MeetingService{upload: upload}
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

func NewMeetingClient(cc grpc.ClientConnInterface) *MeetingClient {
	return &MeetingClient{service: meetingv1.NewMeetingServiceClient(cc)}
}
