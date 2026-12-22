package repository

import (
	"errors"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
)

func mapError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return interfaces.ErrNotFound
	}

	if pgErr, ok := errors.AsType[*pgconn.PgError](
		err,
	); ok && pgErr.Code == pgerrcode.UniqueViolation {
		return interfaces.ErrAlreadyExists
	}

	return err
}
