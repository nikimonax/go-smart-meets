package domain

import "uuid"

type (
	UserID = uuid.UUID
)

func NewUserID() UserID {
	return uuid.New()
}
