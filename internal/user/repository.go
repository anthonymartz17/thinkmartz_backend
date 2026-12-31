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
	// DeleteFollow removes the follow from f.FollowerID to f.FolloweeID,
	// reporting whether a row was removed. Deleting a follow that doesn't
	// exist returns false, nil; the followee's existence is not checked.
	DeleteFollow(ctx context.Context, f Follow) (bool, error)
}
