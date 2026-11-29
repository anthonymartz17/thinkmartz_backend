package feed_test

import (
	"context"
	"testing"
	"time"

	"github.com/anthonymartz17/thinkmartz_backend/internal/config"
	"github.com/anthonymartz17/thinkmartz_backend/internal/feed"
	"github.com/anthonymartz17/thinkmartz_backend/internal/post"
	redisClient "github.com/anthonymartz17/thinkmartz_backend/internal/redis"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testPageSize = 20

func TestAddToFeed(t *testing.T) {
	t.Run("adds post to follower's feed", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()

		followerID := uuid.New()
		p := post.Post{
			ID:        uuid.New(),
			CreatedAt: time.Now(),
		}
		key := feed.Key(followerID)
		require.NoError(t, client.ZAdd(ctx, key, redis.Z{Score: 0, Member: uuid.NewString()}).Err(),
			"seed the feed key so the fan-out script doesn't skip it")

		// act
		gotErr := redisRepo.AddToFeed(ctx, p, []uuid.UUID{followerID})

		// assert
		require.NoError(t, gotErr)
		score, err := client.ZScore(ctx, key, p.ID.String()).Result()
		require.NoError(t, err, "post should exist in follower's feed")
		assert.Equal(t, float64(p.CreatedAt.UnixMicro()), score, "score should match post's CreatedAt")
	})

	t.Run("context cancelled", func(t *testing.T) {
		// arrange
		redisRepo, _ := newTestRedisRepo(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		followerID := uuid.New()
		p := post.Post{
			ID:        uuid.New(),
			CreatedAt: time.Now(),
		}

		// act
		gotErr := redisRepo.AddToFeed(ctx, p, []uuid.UUID{followerID})

		// assert
		assert.Error(t, gotErr)
	})

	t.Run("skips when follower's feed does not exist", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()

		followerID := uuid.New()
		key := feed.Key(followerID)
		p := post.Post{
			ID:        uuid.New(),
			CreatedAt: time.Now(),
		}

		// act
		gotErr := redisRepo.AddToFeed(ctx, p, []uuid.UUID{followerID})

		// assert
		require.NoError(t, gotErr)
		exists, err := client.Exists(ctx, key).Result()
		require.NoError(t, err)
		assert.Zero(t, exists, "fan-out should skip, not create, a missing feed")
	})

	t.Run("trims to the max feed size", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()
		followerID := uuid.New()
		key := feed.Key(followerID)

		now := time.Now()
		oldest := uuid.New()
		ids := make([]uuid.UUID, feed.FeedMaxSize)
		for i := range feed.FeedMaxSize {
			id := uuid.New()
			if i == 0 {
				id = oldest
			}
			ids[i] = id
			// earlier index = older: i=0 is oldest.
			seedMember(ctx, t, client, key, id, now.Add(time.Duration(i)*time.Second))
		}

		p := post.Post{
			ID:        uuid.New(),
			CreatedAt: now.Add(time.Duration(feed.FeedMaxSize) * time.Second), // newest
		}

		// act
		gotErr := redisRepo.AddToFeed(ctx, p, []uuid.UUID{followerID})

		// assert
		require.NoError(t, gotErr)
		card, err := client.ZCard(ctx, key).Result()
		require.NoError(t, err)
		assert.EqualValues(t, feed.FeedMaxSize, card, "feed should be trimmed to FeedMaxSize, not FeedMaxSize+1")

		_, err = client.ZScore(ctx, key, p.ID.String()).Result()
		assert.NoError(t, err, "newly added post should be present")

		_, err = client.ZScore(ctx, key, oldest.String()).Result()
		assert.ErrorIs(t, err, redis.Nil, "the single oldest member should have been evicted")
	})

	t.Run("empty followerIDs is a no-op", func(t *testing.T) {
		// arrange
		redisRepo, _ := newTestRedisRepo(t)
		ctx := t.Context()
		p := post.Post{ID: uuid.New(), CreatedAt: time.Now()}

		// act
		gotErr := redisRepo.AddToFeed(ctx, p, nil)

		// assert
		assert.NoError(t, gotErr)
	})
}

func TestRemoveFromFeeds(t *testing.T) {
	t.Run("removes the post from the follower's feed", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()
		followerID := uuid.New()
		key := feed.Key(followerID)
		postID := uuid.New()
		seedMember(ctx, t, client, key, postID, time.Now())

		// act
		gotErr := redisRepo.RemoveFromFeeds(ctx, postID, []uuid.UUID{followerID})

		// assert
		require.NoError(t, gotErr)
		_, err := client.ZScore(ctx, key, postID.String()).Result()
		assert.ErrorIs(t, err, redis.Nil, "post should no longer be in the follower's feed")
	})

	t.Run("missing member is a no-op", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()
		followerID := uuid.New()
		key := feed.Key(followerID)
		seedMember(ctx, t, client, key, uuid.New(), time.Now())

		// act
		gotErr := redisRepo.RemoveFromFeeds(ctx, uuid.New(), []uuid.UUID{followerID})

		// assert
		assert.NoError(t, gotErr, "removing a member that was never added should not error")
	})

	t.Run("empty followerIDs is a no-op", func(t *testing.T) {
		// arrange
		redisRepo, _ := newTestRedisRepo(t)

		// act
		gotErr := redisRepo.RemoveFromFeeds(t.Context(), uuid.New(), nil)

		// assert
		assert.NoError(t, gotErr)
	})

	t.Run("context cancelled", func(t *testing.T) {
		// arrange
		redisRepo, _ := newTestRedisRepo(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		// act
		gotErr := redisRepo.RemoveFromFeeds(ctx, uuid.New(), []uuid.UUID{uuid.New()})

		// assert
		assert.Error(t, gotErr)
	})
}

func TestGet(t *testing.T) {
	t.Run("returns newest first", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()
		userID := uuid.New()
		key := feed.Key(userID)

		oldest := uuid.New()
		middle := uuid.New()
		newest := uuid.New()
		now := time.Now()
		seedMember(ctx, t, client, key, oldest, now.Add(-2*time.Hour))
		seedMember(ctx, t, client, key, middle, now.Add(-1*time.Hour))
		seedMember(ctx, t, client, key, newest, now)

		// act
		gotIDs, gotErr := redisRepo.Get(ctx, userID, testPageSize)

		// assert
		require.NoError(t, gotErr)
		assert.Equal(t, []uuid.UUID{newest, middle, oldest}, gotIDs, "should be ordered newest to oldest")
	})

	t.Run("respects the limit", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()
		userID := uuid.New()
		key := feed.Key(userID)

		const seeded = testPageSize + 5
		now := time.Now()
		ids := make([]uuid.UUID, seeded)
		for i := range seeded {
			id := uuid.New()
			ids[i] = id
			// earlier index = older: i=0 is oldest, i=seeded-1 is newest
			seedMember(ctx, t, client, key, id, now.Add(time.Duration(i)*time.Second))
		}

		// act
		gotIDs, gotErr := redisRepo.Get(ctx, userID, testPageSize)

		// assert
		require.NoError(t, gotErr)
		require.Len(t, gotIDs, testPageSize, "should cap at the given limit")

		wantNewest := make([]uuid.UUID, testPageSize)
		for i := range wantNewest {
			wantNewest[i] = ids[seeded-1-i] // newest (highest index) first
		}
		assert.Equal(t, wantNewest, gotIDs, "should return the limit newest entries")
	})

	t.Run("missing key", func(t *testing.T) {
		// arrange
		redisRepo, _ := newTestRedisRepo(t)
		ctx := t.Context()

		// act
		gotIDs, gotErr := redisRepo.Get(ctx, uuid.New(), testPageSize)

		// assert
		assert.NoError(t, gotErr)
		assert.Empty(t, gotIDs)
	})

	t.Run("refreshes the TTL", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()
		userID := uuid.New()
		key := feed.Key(userID)
		seedMember(ctx, t, client, key, uuid.New(), time.Now())
		require.NoError(t, client.Expire(ctx, key, 5*time.Second).Err(), "start with a short TTL")

		// act
		_, gotErr := redisRepo.Get(ctx, userID, testPageSize)

		// assert
		require.NoError(t, gotErr)
		ttl, err := client.TTL(ctx, key).Result()
		require.NoError(t, err)
		assert.InDelta(t, (7 * 24 * time.Hour).Seconds(), ttl.Seconds(), 5, "TTL should be refreshed to ~7 days")
	})

	t.Run("invalid member", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()
		userID := uuid.New()
		key := feed.Key(userID)
		require.NoError(t, client.ZAdd(ctx, key, redis.Z{Score: 1, Member: "not-a-uuid"}).Err())

		// act
		_, gotErr := redisRepo.Get(ctx, userID, testPageSize)

		// assert
		assert.Error(t, gotErr)
	})
}

// seedMember adds a single raw sorted-set entry, bypassing Set entirely, so
// Get's tests never depend on Set's correctness.
func seedMember(ctx context.Context, t *testing.T, client *redis.Client, key string, id uuid.UUID, createdAt time.Time) {
	t.Helper()
	err := client.ZAdd(ctx, key, redis.Z{Score: float64(createdAt.UnixMicro()), Member: id.String()}).Err()
	require.NoError(t, err, "failed to seed feed member")
}

func TestSet(t *testing.T) {
	t.Run("writes entries with their scores", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()
		userID := uuid.New()
		key := feed.Key(userID)

		entryA := feed.Entry{PostID: uuid.New(), CreatedAt: time.Now().Add(-time.Hour)}
		entryB := feed.Entry{PostID: uuid.New(), CreatedAt: time.Now()}

		// act
		gotErr := redisRepo.Set(ctx, userID, []feed.Entry{entryA, entryB})

		// assert
		require.NoError(t, gotErr)

		scoreA, err := client.ZScore(ctx, key, entryA.PostID.String()).Result()
		require.NoError(t, err)
		assert.Equal(t, float64(entryA.CreatedAt.UnixMicro()), scoreA)

		scoreB, err := client.ZScore(ctx, key, entryB.PostID.String()).Result()
		require.NoError(t, err)
		assert.Equal(t, float64(entryB.CreatedAt.UnixMicro()), scoreB)
	})

	t.Run("sets the TTL", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()
		userID := uuid.New()
		key := feed.Key(userID)
		entry := feed.Entry{PostID: uuid.New(), CreatedAt: time.Now()}

		// act
		gotErr := redisRepo.Set(ctx, userID, []feed.Entry{entry})

		// assert
		require.NoError(t, gotErr)
		ttl, err := client.TTL(ctx, key).Result()
		require.NoError(t, err)
		assert.InDelta(t, (7 * 24 * time.Hour).Seconds(), ttl.Seconds(), 5, "TTL should be set to ~7 days")
	})

	t.Run("empty feed is a no-op", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()
		userID := uuid.New()
		key := feed.Key(userID)

		// act
		gotErr := redisRepo.Set(ctx, userID, nil)

		// assert
		require.NoError(t, gotErr)
		exists, err := client.Exists(ctx, key).Result()
		require.NoError(t, err)
		assert.Zero(t, exists, "key should never be created for an empty feed")
	})

	t.Run("context cancelled", func(t *testing.T) {
		// arrange
		redisRepo, _ := newTestRedisRepo(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		entry := feed.Entry{PostID: uuid.New(), CreatedAt: time.Now()}

		// act
		gotErr := redisRepo.Set(ctx, uuid.New(), []feed.Entry{entry})

		// assert
		assert.Error(t, gotErr)
	})
}

func TestInvalidateFeedByUser(t *testing.T) {
	t.Run("deletes an existing feed", func(t *testing.T) {
		// arrange
		redisRepo, client := newTestRedisRepo(t)
		ctx := t.Context()
		userID := uuid.New()
		key := feed.Key(userID)
		seedMember(ctx, t, client, key, uuid.New(), time.Now())

		// act
		gotErr := redisRepo.InvalidateFeedByUser(ctx, userID)

		// assert
		require.NoError(t, gotErr)
		exists, err := client.Exists(ctx, key).Result()
		require.NoError(t, err)
		assert.Zero(t, exists, "feed key should no longer exist after invalidation")
	})

	t.Run("missing key is a no-op", func(t *testing.T) {
		// arrange
		redisRepo, _ := newTestRedisRepo(t)

		// act
		gotErr := redisRepo.InvalidateFeedByUser(t.Context(), uuid.New())

		// assert
		assert.NoError(t, gotErr)
	})

	t.Run("context cancelled", func(t *testing.T) {
		// arrange
		redisRepo, _ := newTestRedisRepo(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		// act
		gotErr := redisRepo.InvalidateFeedByUser(ctx, uuid.New())

		// assert
		assert.Error(t, gotErr)
	})
}

func newTestRedisRepo(t *testing.T) (*feed.RedisRepository, *redis.Client) {
	t.Helper()

	cfg, err := config.Load()
	require.NoError(t, err, "configuration failed to load")

	client := redisClient.NewRedisClient(cfg.Redis)
	return feed.NewRedisRepo(client), client
}
