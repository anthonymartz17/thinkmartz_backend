package user_test

import (
	"errors"
	"testing"

	"github.com/anthonymartz17/thinkmartz_backend/internal/config"
	"github.com/anthonymartz17/thinkmartz_backend/internal/user"
	"github.com/anthonymartz17/thinkmartz_backend/internal/user/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const testThreshold config.CelebrityFollowersThreshold = 10

func TestFollow(t *testing.T) {
	ctx := t.Context()
	follower := uuid.New()
	followee := uuid.New()
	f := user.Follow{FollowerID: follower, FolloweeID: followee}

	t.Run("self-follow returns ErrSelfFollow, no repo or invalidator calls", func(t *testing.T) {
		// arrange
		svc, _, _ := newTestService(t, zap.NewNop())

		// act
		gotErr := svc.Follow(ctx, user.Follow{FollowerID: follower, FolloweeID: follower})

		// assert
		assert.ErrorIs(t, gotErr, user.ErrSelfFollow)
	})

	t.Run("SaveFollow error is returned, GetFollowerCount and invalidator never called", func(t *testing.T) {
		// arrange
		svc, mockRepo, _ := newTestService(t, zap.NewNop())
		saveErr := errors.New("save failed")
		mockRepo.EXPECT().SaveFollow(ctx, f).Return(false, saveErr)

		// act
		gotErr := svc.Follow(ctx, f)

		// assert
		assert.ErrorIs(t, gotErr, saveErr)
	})

	t.Run("duplicate follow is a no-op: skips celebrity check and invalidation", func(t *testing.T) {
		// arrange
		svc, mockRepo, _ := newTestService(t, zap.NewNop())
		mockRepo.EXPECT().SaveFollow(ctx, f).Return(false, nil)

		// act
		gotErr := svc.Follow(ctx, f)

		// assert
		// No .EXPECT() set on GetFollowerCount/InvalidateFeedByUser, so gomock
		// fails the test if Follow calls either for a no-op save.
		assert.NoError(t, gotErr)
	})

	t.Run("celebrity boundary: follower count == threshold skips invalidation", func(t *testing.T) {
		// arrange
		svc, mockRepo, _ := newTestService(t, zap.NewNop())
		mockRepo.EXPECT().SaveFollow(ctx, f).Return(true, nil)
		mockRepo.EXPECT().GetFollowerCount(ctx, followee).Return(int(testThreshold), nil)

		// act
		gotErr := svc.Follow(ctx, f)

		// assert
		assert.NoError(t, gotErr)
	})

	t.Run("non-celebrity boundary: count == threshold-1 invalidates the follower's feed", func(t *testing.T) {
		// arrange
		svc, mockRepo, mockInvalidator := newTestService(t, zap.NewNop())
		mockRepo.EXPECT().SaveFollow(ctx, f).Return(true, nil)
		mockRepo.EXPECT().GetFollowerCount(ctx, followee).Return(int(testThreshold)-1, nil)
		mockInvalidator.EXPECT().InvalidateFeedByUser(ctx, follower).Return(nil)

		// act
		gotErr := svc.Follow(ctx, f)

		// assert
		assert.NoError(t, gotErr)
	})

	t.Run("GetFollowerCount error fails open to non-celebrity and logs a warning", func(t *testing.T) {
		// arrange
		core, logs := observer.New(zap.WarnLevel)
		svc, mockRepo, mockInvalidator := newTestService(t, zap.New(core))
		countErr := errors.New("db down")
		mockRepo.EXPECT().SaveFollow(ctx, f).Return(true, nil)
		mockRepo.EXPECT().GetFollowerCount(ctx, followee).Return(0, countErr)
		mockInvalidator.EXPECT().InvalidateFeedByUser(ctx, follower).Return(nil)

		// act
		gotErr := svc.Follow(ctx, f)

		// assert
		assert.NoError(t, gotErr)
		assert.Equal(t, 1, logs.FilterMessage("get follower count failed").Len())
	})

	t.Run("invalidation failure is logged, not returned", func(t *testing.T) {
		// arrange
		core, logs := observer.New(zap.WarnLevel)
		svc, mockRepo, mockInvalidator := newTestService(t, zap.New(core))
		invalidateErr := errors.New("redis down")
		mockRepo.EXPECT().SaveFollow(ctx, f).Return(true, nil)
		mockRepo.EXPECT().GetFollowerCount(ctx, followee).Return(0, nil)
		mockInvalidator.EXPECT().InvalidateFeedByUser(ctx, follower).Return(invalidateErr)

		// act
		gotErr := svc.Follow(ctx, f)

		// assert
		assert.NoError(t, gotErr, "invalidation failure should only be logged, not returned")
		assert.Equal(t, 1, logs.FilterMessage("invalidate feed failed").Len())
	})
}

func TestUnfollow(t *testing.T) {
	ctx := t.Context()
	follower := uuid.New()
	followee := uuid.New()
	f := user.Follow{FollowerID: follower, FolloweeID: followee}

	t.Run("self-unfollow returns ErrSelfFollow, no repo or invalidator calls", func(t *testing.T) {
		// arrange
		svc, _, _ := newTestService(t, zap.NewNop())

		// act
		gotErr := svc.Unfollow(ctx, user.Follow{FollowerID: follower, FolloweeID: follower})

		// assert
		assert.ErrorIs(t, gotErr, user.ErrSelfFollow)
	})

	t.Run("not following: DeleteFollow reports not-removed, invalidator never called", func(t *testing.T) {
		// arrange
		svc, mockRepo, _ := newTestService(t, zap.NewNop())
		mockRepo.EXPECT().GetFollowerCount(ctx, followee).Return(int(testThreshold)-1, nil)
		mockRepo.EXPECT().DeleteFollow(ctx, f).Return(false, nil)

		// act
		gotErr := svc.Unfollow(ctx, f)

		// assert
		assert.NoError(t, gotErr)
	})

	t.Run("DeleteFollow error is returned", func(t *testing.T) {
		// arrange
		svc, mockRepo, _ := newTestService(t, zap.NewNop())
		deleteErr := errors.New("delete failed")
		mockRepo.EXPECT().GetFollowerCount(ctx, followee).Return(int(testThreshold)-1, nil)
		mockRepo.EXPECT().DeleteFollow(ctx, f).Return(false, deleteErr)

		// act
		gotErr := svc.Unfollow(ctx, f)

		// assert
		assert.ErrorIs(t, gotErr, deleteErr)
	})

	t.Run("celebrity boundary: follower count == threshold skips invalidation", func(t *testing.T) {
		// arrange
		svc, mockRepo, _ := newTestService(t, zap.NewNop())
		mockRepo.EXPECT().GetFollowerCount(ctx, followee).Return(int(testThreshold), nil)
		mockRepo.EXPECT().DeleteFollow(ctx, f).Return(true, nil)

		// act
		gotErr := svc.Unfollow(ctx, f)

		// assert
		assert.NoError(t, gotErr)
	})

	t.Run("non-celebrity boundary: count == threshold-1 invalidates the follower's feed", func(t *testing.T) {
		// arrange
		svc, mockRepo, mockInvalidator := newTestService(t, zap.NewNop())
		mockRepo.EXPECT().GetFollowerCount(ctx, followee).Return(int(testThreshold)-1, nil)
		mockRepo.EXPECT().DeleteFollow(ctx, f).Return(true, nil)
		mockInvalidator.EXPECT().InvalidateFeedByUser(ctx, follower).Return(nil)

		// act
		gotErr := svc.Unfollow(ctx, f)

		// assert
		assert.NoError(t, gotErr)
	})

	t.Run("GetFollowerCount error is returned; DeleteFollow and invalidator never called", func(t *testing.T) {
		// arrange
		svc, mockRepo, _ := newTestService(t, zap.NewNop())
		countErr := errors.New("db down")
		mockRepo.EXPECT().GetFollowerCount(ctx, followee).Return(0, countErr)

		// act
		gotErr := svc.Unfollow(ctx, f)

		// assert
		assert.ErrorIs(t, gotErr, countErr)
	})

	t.Run("followee not found returns ErrUserNotFound", func(t *testing.T) {
		// arrange
		svc, mockRepo, _ := newTestService(t, zap.NewNop())
		mockRepo.EXPECT().GetFollowerCount(ctx, followee).Return(0, user.ErrUserNotFound)

		// act
		gotErr := svc.Unfollow(ctx, f)

		// assert
		assert.ErrorIs(t, gotErr, user.ErrUserNotFound)
	})

	t.Run("invalidation failure is logged, not returned", func(t *testing.T) {
		// arrange
		core, logs := observer.New(zap.WarnLevel)
		svc, mockRepo, mockInvalidator := newTestService(t, zap.New(core))
		invalidateErr := errors.New("redis down")
		mockRepo.EXPECT().GetFollowerCount(ctx, followee).Return(int(testThreshold)-1, nil)
		mockRepo.EXPECT().DeleteFollow(ctx, f).Return(true, nil)
		mockInvalidator.EXPECT().InvalidateFeedByUser(ctx, follower).Return(invalidateErr)

		// act
		gotErr := svc.Unfollow(ctx, f)

		// assert
		assert.NoError(t, gotErr, "invalidation failure should only be logged, not returned")
		assert.Equal(t, 1, logs.FilterMessage("unfollow: invalidate feed failed").Len())
	})
}

func newTestService(t *testing.T, logger *zap.Logger) (user.Service, *mocks.MockRepository, *mocks.MockFeedInvalidator) {
	t.Helper()

	ctrl := gomock.NewController(t)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockInvalidator := mocks.NewMockFeedInvalidator(ctrl)
	svc := user.NewService(mockRepo, mockInvalidator, logger, testThreshold)

	return svc, mockRepo, mockInvalidator
}
