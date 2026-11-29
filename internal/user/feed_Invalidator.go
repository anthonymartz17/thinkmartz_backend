package user

import (
	"context"

	"github.com/google/uuid"
)

// FeedInvalidator invalidates a user's cached feed so it's rebuilt from
// Postgres on next read, reflecting a relationship change (e.g. a new follow).
type FeedInvalidator interface {
	InvalidateFeedByUser(ctx context.Context, userID uuid.UUID) error
}
