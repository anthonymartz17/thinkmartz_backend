package user

import (
	"context"

	"github.com/google/uuid"
)

// Repository persists user relationships.
type Repository interface {
	SaveFollow(ctx context.Context, f Follow) (bool, error)
	GetFollowerCount(ctx context.Context, userID uuid.UUID) (int, error)
	DeleteFollow(ctx context.Context, f Follow) (bool, error)
}
