package worker

import "context"

type errHolder struct {
	err error
}

func (holder *errHolder) Err() error {
	return holder.err
}

func (holder *errHolder) SaveErr(f func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		holder.err = f(ctx)
		return holder.err
	}
}
