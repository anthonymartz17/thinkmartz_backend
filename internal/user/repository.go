package user

import (
	"context"

	"github.com/google/uuid"
)

// Repository persists user relationships.
type Repository interface {
	// SaveFollow records that f.FollowerID follows f.FolloweeID.
	// Saving an existing follow is a no-op. Returns ErrUserNotFound
	// if the followee does not exist.
	SaveFollow(ctx context.Context, f Follow) (bool, error)
	// GetFollowerCount returns userID's follower count. Returns
	// ErrUserNotFound if userID does not exist.
	GetFollowerCount(ctx context.Context, userID uuid.UUID) (int, error)
}
