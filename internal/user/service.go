package user

import "context"

// Service defines methods a concrete implementation must provide to be used by Handler.
type Service interface {
	Follow(ctx context.Context, f Follow) error
	Unfollow(ctx context.Context, f Follow) error
}
