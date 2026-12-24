package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	_foreignKeyViolation = "23503"
	_followeeFKey        = "follows_followee_id_fkey"
)

var _ Repository = (*PostgresRepository)(nil)

// PostgresRepository is the Postgres-backed Repository.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository returns a Repository backed by db.
func NewPostgresRepository(p *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: p}
}

// SaveFollow records that f.FollowerID follows f.FolloweeID.
// Returns true for created follow and false if the follow already existed (no-op), and
// ErrUserNotFound if the followee does not exist.
func (r *PostgresRepository) SaveFollow(ctx context.Context, f Follow) (bool, error) {
	const query = `
		INSERT INTO follows (follower_id, followee_id)
		VALUES ($1, $2)
		ON CONFLICT (follower_id, followee_id) DO NOTHING`

	tag, err := r.pool.Exec(ctx, query, f.FollowerID, f.FolloweeID)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) &&
			pgErr.Code == _foreignKeyViolation &&
			pgErr.ConstraintName == _followeeFKey {
			return false, ErrUserNotFound
		}
		return false, fmt.Errorf("save follow: %w", err)
	}

	return tag.RowsAffected() == 1, nil

}

// DeleteFollow removes the follow relationship from follower to followee.
// It reports whether a row was removed: false means the follower was not
// following the followee, which is not an error. Existence of the followee
// is not checked here; FK constraints don't fire on DELETE.
func (r *PostgresRepository) DeleteFollow(ctx context.Context, f Follow) (bool, error) {
	const query = `
		DELETE FROM follows
		WHERE follower_id = $1 AND followee_id = $2`

	tag, err := r.pool.Exec(ctx, query, f.FollowerID, f.FolloweeID)
	if err != nil {
		return false, fmt.Errorf("delete follow: %w", err)
	}

	return tag.RowsAffected() == 1, nil
}

// GetFollowerCount returns userID's follower count, maintained by a trigger
// on the follows table rather than computed on read. Returns ErrUserNotFound
// if userID does not exist.
func (r *PostgresRepository) GetFollowerCount(ctx context.Context, userID uuid.UUID) (int, error) {
	query := `
	  SELECT follower_count FROM users
		WHERE id = $1
	`
	var followerCount int

	if err := r.pool.QueryRow(ctx, query, userID).Scan(&followerCount); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrUserNotFound
		}
		return 0, fmt.Errorf("get follower count: %w", err)
	}
	return followerCount, nil
}
