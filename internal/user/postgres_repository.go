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

// SaveFollow inserts the follow, skipping duplicates.
func (r *PostgresRepository) SaveFollow(ctx context.Context, f Follow) error {
	const query = `
		INSERT INTO follows (follower_id, followee_id)
		VALUES ($1, $2)
		ON CONFLICT (follower_id, followee_id) DO NOTHING`

	if _, err := r.pool.Exec(ctx, query, f.FollowerID, f.FolloweeID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) &&
			pgErr.Code == _foreignKeyViolation &&
			pgErr.ConstraintName == _followeeFKey {
			return ErrUserNotFound
		}
		return fmt.Errorf("save follow: %w", err)
	}
	return nil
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
