package user

import (
	"context"

	"github.com/anthonymartz17/thinkmartz_backend/internal/config"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Service defines methods a concrete implementation must provide to be used by Handler.
type Service interface {
	Follow(ctx context.Context, f Follow) error
}

// validates service implements Service
var _ Service = (*service)(nil)

// service manages user relationships — currently just following — and
// invalidates a follower's cached feed when a follow should change what
// they see next.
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
