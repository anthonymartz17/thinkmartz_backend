package user_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/anthonymartz17/thinkmartz_backend/internal/auth"
	"github.com/anthonymartz17/thinkmartz_backend/internal/config"
	"github.com/anthonymartz17/thinkmartz_backend/internal/database"
	"github.com/anthonymartz17/thinkmartz_backend/internal/user"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaveFollow(t *testing.T) {
	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		follower := newTestUser(ctx, t, pool)
		followee := newTestUser(ctx, t, pool)

		// act
		gotCreated, gotErr := repo.SaveFollow(ctx, user.Follow{FollowerID: follower.ID, FolloweeID: followee.ID})

		// assert
		require.NoError(t, gotErr)
		assert.True(t, gotCreated, "should report created for a new follow")
		assert.Equal(t, 1, countFollows(ctx, t, pool, follower.ID, followee.ID))
		assert.Equal(t, 1, followerCount(ctx, t, pool, followee.ID), "follows trigger should increment the followee's follower_count")
	})

	t.Run("saving an existing follow is a no-op", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		follower := newTestUser(ctx, t, pool)
		followee := newTestUser(ctx, t, pool)
		f := user.Follow{FollowerID: follower.ID, FolloweeID: followee.ID}
		_, setupErr := repo.SaveFollow(ctx, f)
		require.NoError(t, setupErr, "failed to set up the initial follow")

		// act
		gotCreated, gotErr := repo.SaveFollow(ctx, f)

		// assert
		assert.NoError(t, gotErr, "re-saving an existing follow should succeed without duplicating it")
		assert.False(t, gotCreated, "should report not-created for a duplicate follow")
		assert.Equal(t, 1, countFollows(ctx, t, pool, follower.ID, followee.ID))
		assert.Equal(t, 1, followerCount(ctx, t, pool, followee.ID), "ON CONFLICT should skip the row, so the trigger must not fire a second time")
	})

	t.Run("fails when followee does not exist", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		follower := newTestUser(ctx, t, pool)

		// act
		gotCreated, gotErr := repo.SaveFollow(ctx, user.Follow{FollowerID: follower.ID, FolloweeID: uuid.New()})

		// assert
		assert.ErrorIs(t, gotErr, user.ErrUserNotFound)
		assert.False(t, gotCreated)
	})

	t.Run("fails when follower does not exist", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		followee := newTestUser(ctx, t, pool)

		// act
		gotCreated, gotErr := repo.SaveFollow(ctx, user.Follow{FollowerID: uuid.New(), FolloweeID: followee.ID})

		// assert
		// Only the followee_id foreign key is translated to ErrUserNotFound
		// today, so a missing follower surfaces as a generic wrapped error.
		assert.Error(t, gotErr)
		assert.NotErrorIs(t, gotErr, user.ErrUserNotFound)
		assert.False(t, gotCreated)
	})

	t.Run("fails when follower and followee are the same user", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		u := newTestUser(ctx, t, pool)

		// act
		gotCreated, gotErr := repo.SaveFollow(ctx, user.Follow{FollowerID: u.ID, FolloweeID: u.ID})

		// assert
		// Pins the DB-level follows_no_self_follow CHECK constraint,
		// independently of any service-layer check.
		assert.Error(t, gotErr)
		assert.False(t, gotCreated)
	})

	t.Run("context cancelled", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		follower := newTestUser(ctx, t, pool)
		followee := newTestUser(ctx, t, pool)
		cancelCtx, cancel := context.WithCancel(ctx)
		cancel()

		// act
		gotCreated, gotErr := repo.SaveFollow(cancelCtx, user.Follow{FollowerID: follower.ID, FolloweeID: followee.ID})

		// assert
		assert.Error(t, gotErr, "should fail when context is already cancelled")
		assert.False(t, gotCreated)
	})
}

func TestDeleteFollow(t *testing.T) {
	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		follower := newTestUser(ctx, t, pool)
		followee := newTestUser(ctx, t, pool)
		f := user.Follow{FollowerID: follower.ID, FolloweeID: followee.ID}
		_, setupErr := repo.SaveFollow(ctx, f)
		require.NoError(t, setupErr, "failed to set up the initial follow")

		// act
		gotRemoved, gotErr := repo.DeleteFollow(ctx, f)

		// assert
		require.NoError(t, gotErr)
		assert.True(t, gotRemoved, "should report removed for an existing follow")
		assert.Equal(t, 0, countFollows(ctx, t, pool, follower.ID, followee.ID))
		assert.Equal(t, 0, followerCount(ctx, t, pool, followee.ID), "follows trigger should decrement the followee's follower_count")
	})

	t.Run("deleting a non-existent follow is a no-op", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		follower := newTestUser(ctx, t, pool)
		followee := newTestUser(ctx, t, pool)

		// act
		gotRemoved, gotErr := repo.DeleteFollow(ctx, user.Follow{FollowerID: follower.ID, FolloweeID: followee.ID})

		// assert
		assert.NoError(t, gotErr, "unfollowing someone you don't follow should not be an error")
		assert.False(t, gotRemoved, "should report not-removed when no follow existed")
		assert.Equal(t, 0, followerCount(ctx, t, pool, followee.ID), "no row was deleted, so the trigger must not fire and drive the count negative")
	})

	t.Run("only removes the given direction", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		a := newTestUser(ctx, t, pool)
		b := newTestUser(ctx, t, pool)
		_, setupErr := repo.SaveFollow(ctx, user.Follow{FollowerID: a.ID, FolloweeID: b.ID})
		require.NoError(t, setupErr, "failed to set up a -> b follow")
		_, setupErr = repo.SaveFollow(ctx, user.Follow{FollowerID: b.ID, FolloweeID: a.ID})
		require.NoError(t, setupErr, "failed to set up b -> a follow")

		// act
		gotRemoved, gotErr := repo.DeleteFollow(ctx, user.Follow{FollowerID: a.ID, FolloweeID: b.ID})

		// assert
		require.NoError(t, gotErr)
		assert.True(t, gotRemoved)
		assert.Equal(t, 0, countFollows(ctx, t, pool, a.ID, b.ID))
		assert.Equal(t, 1, countFollows(ctx, t, pool, b.ID, a.ID), "the reverse follow must be left untouched")
		assert.Equal(t, 0, followerCount(ctx, t, pool, b.ID))
		assert.Equal(t, 1, followerCount(ctx, t, pool, a.ID))
	})

	t.Run("followee does not exist", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		follower := newTestUser(ctx, t, pool)

		// act
		gotRemoved, gotErr := repo.DeleteFollow(ctx, user.Follow{FollowerID: follower.ID, FolloweeID: uuid.New()})

		// assert
		// FK constraints don't fire on DELETE, so a missing followee is
		// indistinguishable from "not following" at this layer.
		assert.NoError(t, gotErr)
		assert.False(t, gotRemoved)
	})

	t.Run("context cancelled", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		follower := newTestUser(ctx, t, pool)
		followee := newTestUser(ctx, t, pool)
		f := user.Follow{FollowerID: follower.ID, FolloweeID: followee.ID}
		_, setupErr := repo.SaveFollow(ctx, f)
		require.NoError(t, setupErr, "failed to set up the initial follow")
		cancelCtx, cancel := context.WithCancel(ctx)
		cancel()

		// act
		gotRemoved, gotErr := repo.DeleteFollow(cancelCtx, f)

		// assert
		assert.Error(t, gotErr, "should fail when context is already cancelled")
		assert.False(t, gotRemoved)
		assert.Equal(t, 1, countFollows(ctx, t, pool, follower.ID, followee.ID), "follow must survive a cancelled delete")
	})
}

func TestGetFollowerCount(t *testing.T) {
	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		followee := newTestUser(ctx, t, pool)
		for range 2 {
			follower := newTestUser(ctx, t, pool)
			_, setupErr := repo.SaveFollow(ctx, user.Follow{FollowerID: follower.ID, FolloweeID: followee.ID})
			require.NoError(t, setupErr, "failed to set up follow")
		}

		// act
		gotCount, gotErr := repo.GetFollowerCount(ctx, followee.ID)

		// assert
		require.NoError(t, gotErr)
		assert.Equal(t, 2, gotCount)
	})

	t.Run("no followers returns 0", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		u := newTestUser(ctx, t, pool)

		// act
		gotCount, gotErr := repo.GetFollowerCount(ctx, u.ID)

		// assert
		require.NoError(t, gotErr)
		assert.Equal(t, 0, gotCount)
	})

	t.Run("user does not exist", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)

		// act
		gotCount, gotErr := repo.GetFollowerCount(ctx, uuid.New())

		// assert
		assert.ErrorIs(t, gotErr, user.ErrUserNotFound)
		assert.Zero(t, gotCount)
	})

	t.Run("context cancelled", func(t *testing.T) {
		// arrange
		ctx := t.Context()
		pool := newTestPool(t)
		repo := user.NewPostgresRepository(pool)
		u := newTestUser(ctx, t, pool)
		cancelCtx, cancel := context.WithCancel(ctx)
		cancel()

		// act
		gotCount, gotErr := repo.GetFollowerCount(cancelCtx, u.ID)

		// assert
		assert.Error(t, gotErr, "should fail when context is already cancelled")
		assert.Zero(t, gotCount)
	})
}

func countFollows(ctx context.Context, t *testing.T, pool *pgxpool.Pool, followerID, followeeID uuid.UUID) int {
	t.Helper()

	var count int
	err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM follows WHERE follower_id = $1 AND followee_id = $2`,
		followerID, followeeID,
	).Scan(&count)
	require.NoError(t, err, "failed to count follows row")

	return count
}

// followerCount reads users.follower_count, maintained by a trigger on the
// follows table — used to confirm the trigger fired exactly once per real
// insert, not once per SaveFollow call.
func followerCount(ctx context.Context, t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) int {
	t.Helper()

	var count int
	err := pool.QueryRow(ctx, `SELECT follower_count FROM users WHERE id = $1`, userID).Scan(&count)
	require.NoError(t, err, "failed to read follower_count")

	return count
}

func newTestUser(ctx context.Context, t *testing.T, pool *pgxpool.Pool) *auth.User {
	t.Helper()

	authRepo := auth.NewPostgresRepository(pool)

	u := &auth.User{
		Email:        fmt.Sprintf("test-%s@email.com", uuid.New().String()),
		Username:     fmt.Sprintf("%s-%s", t.Name(), uuid.New().String()[:8]),
		PasswordHash: "fake-hashed-password",
	}
	require.NoError(t, authRepo.Save(ctx, u), "failed to seed test user")

	t.Cleanup(func() {
		// ON DELETE CASCADE on follows' follower_id/followee_id also removes
		// any follow rows referencing this user, so no separate cleanup
		// is needed for those.
		_, err := pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, u.ID)
		if err != nil {
			t.Logf("cleanup failed: %v", err)
		}
	})

	return u
}

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	cfg, err := config.Load()
	require.NoError(t, err, "configuration failed to load")

	pool, err := database.NewPool(t.Context(), cfg.DB)
	require.NoError(t, err, "failed to create database pool")

	return pool
}
