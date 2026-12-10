package cli

import (
	"context"

	"github.com/nikimonax/go-smart-meets/internal/client"
)

type Context struct {
	context.Context
	C *client.Client
}
