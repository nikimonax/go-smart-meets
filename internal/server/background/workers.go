package background

import (
	"github.com/riverqueue/river"

	"github.com/nikimonax/go-smart-meets/internal/impl/background/worker"
)

func RegisterWorkers(workers *river.Workers) error {
	if err := river.AddWorkerSafely(workers, new(worker.MeetingProcessWorker)); err != nil {
		return err
	}

	return nil
}
