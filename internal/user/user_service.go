package user

import (
	"context"
	"fmt"

	"github.com/anthonymartz17/thinkmartz_backend/internal/config"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// validates service implements Service
var _ Service = (*service)(nil)

// service manages user relationships — following and unfollowing — and
// invalidates a follower's cached feed when a follow or unfollow should
// change what they see next.
type service struct {
	repo                        Repository
	logger                      *zap.Logger
	celebrityFollowersThreshold int
	feedInvalidator             FeedInvalidator
}

// NewService builds a Service from its repository, feed invalidator,
// logger, and celebrity follower-count threshold.
func NewService(r Repository, fi FeedInvalidator, l *zap.Logger, threshold config.CelebrityFollowersThreshold) Service {
	return &service{
		repo:                        r,
		feedInvalidator:             fi,
		logger:                      l,
		celebrityFollowersThreshold: int(threshold),
	}
}

// Follow records that f.FollowerID follows f.FolloweeID, if follow request is not a duplicate,
// the follower's cached feed is invalidated so the next read rebuilds it with the
// followee's posts. Celebrity posts are merged at read time, so following
// a celebrity leaves the cache alone.
func (s *service) Follow(ctx context.Context, f Follow) error {
	if f.FollowerID == f.FolloweeID {
		return ErrSelfFollow
	}

	created, err := s.repo.SaveFollow(ctx, f)

	if err != nil {
		return err
	}

	if !created {
		return nil
	}

	if s.isCelebrity(ctx, f.FolloweeID) {
		return nil
	}

	if err := s.feedInvalidator.InvalidateFeedByUser(ctx, f.FollowerID); err != nil {
		s.logger.Warn("invalidate feed failed",
			zap.Error(err),
			zap.Stringer("user_id", f.FollowerID),
		)
	}

	return nil
}

// Unfollow removes the follow relationship from f.FollowerID to f.FolloweeID.
// It is idempotent: unfollowing someone you don't follow returns nil.
// Returns ErrSelfFollow if both IDs match and ErrUserNotFound if the
// followee doesn't exist.
func (s *service) Unfollow(ctx context.Context, f Follow) error {
	if f.FollowerID == f.FolloweeID {
		return ErrSelfFollow
	}
	// Read the count directly, not via isCelebrity (which swallows errors):
	// it doubles as the existence check behind the 404 (FKs don't fire on
	// DELETE) and as the celebrity check. Read before the DELETE, since the
	// trigger decrements follower_count after it.
	count, err := s.repo.GetFollowerCount(ctx, f.FolloweeID)
	if err != nil {
		return fmt.Errorf("unfollow: %w", err)
	}

	isCeleb := count >= s.celebrityFollowersThreshold

	removed, err := s.repo.DeleteFollow(ctx, f)
	if err != nil {
		return err
	}

	if !removed {
		return nil
	}

	// Celebrity posts aren't fanned out, so there's nothing cached to clear.
	// Known gap: posts fanned out before the followee crossed the threshold
	// stay in the feed until newer entries push them out.
	if isCeleb {
		return nil
	}

	if err := s.feedInvalidator.InvalidateFeedByUser(ctx, f.FollowerID); err != nil {
		s.logger.Warn("unfollow: invalidate feed failed",
			zap.String("follower_id", f.FollowerID.String()),
			zap.String("followee_id", f.FolloweeID.String()),
			zap.Error(err),
		)
	}

	return nil
}

// isCelebrity reports whether userID is at or above the celebrity threshold.
// On a lookup error it logs and returns false, so the caller fails toward
// treating userID as a regular (non-celebrity) account.
func (s *service) isCelebrity(ctx context.Context, userID uuid.UUID) bool {
	count, err := s.repo.GetFollowerCount(ctx, userID)
	if err != nil {
		s.logger.Warn("get follower count failed",
			zap.Error(err),
			zap.Stringer("user_id", userID),
		)
		return false
	}
	return count >= s.celebrityFollowersThreshold
}
