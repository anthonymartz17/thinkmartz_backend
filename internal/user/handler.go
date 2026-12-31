package user

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/anthonymartz17/thinkmartz_backend/internal/transport/http/middleware"
	"github.com/anthonymartz17/thinkmartz_backend/internal/transport/http/response"
)

const (
	msgInvalidUserID  = "invalid user id"
	msgSelfFollow     = "cannot follow yourself"
	msgSelfUnfollow   = "cannot unfollow yourself"
	msgUserNotFound   = "user not found"
	msgInternalServer = "internal server error"
)

// Handler serves the user endpoints.
type Handler struct {
	service Service
	logger  *zap.Logger
}

// NewHandler returns a Handler backed by srv.
func NewHandler(srv Service, logger *zap.Logger) *Handler {
	return &Handler{service: srv, logger: logger}
}

// Follow handles PUT /users/{userID}/follow: the caller follows userID.
// Idempotent: following an already-followed user returns 204.
func (h *Handler) Follow(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	followeeID, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		response.WriteError(w, http.StatusBadRequest, msgInvalidUserID)
		return
	}

	followerID, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		h.logger.Error("user id missing from context")
		response.WriteError(w, http.StatusInternalServerError, msgInternalServer)
		return
	}

	f := Follow{FollowerID: followerID, FolloweeID: followeeID}

	if err := h.service.Follow(ctx, f); err != nil {
		switch {
		case errors.Is(err, ErrSelfFollow):
			response.WriteError(w, http.StatusBadRequest, msgSelfFollow)
		case errors.Is(err, ErrUserNotFound):
			response.WriteError(w, http.StatusNotFound, msgUserNotFound)
		default:
			h.logger.Error("follow failed",
				zap.Error(err),
				zap.Stringer("user_id", followerID),
				zap.Stringer("followee_id", followeeID),
			)
			response.WriteError(w, http.StatusInternalServerError, msgInternalServer)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Unfollow handles DELETE /users/{userID}/follow: the caller unfollows userID.
// Idempotent: unfollowing a user you don't follow returns 204; a user that doesn't exist returns 404.
func (h *Handler) Unfollow(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	followeeID, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		response.WriteError(w, http.StatusBadRequest, msgInvalidUserID)
		return
	}

	followerID, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		h.logger.Error("user id missing from context")
		response.WriteError(w, http.StatusInternalServerError, msgInternalServer)
		return
	}

	f := Follow{FollowerID: followerID, FolloweeID: followeeID}

	if err := h.service.Unfollow(ctx, f); err != nil {
		switch {
		case errors.Is(err, ErrSelfFollow):
			response.WriteError(w, http.StatusBadRequest, msgSelfUnfollow)
		case errors.Is(err, ErrUserNotFound):
			response.WriteError(w, http.StatusNotFound, msgUserNotFound)
		default:
			h.logger.Error("unfollow failed",
				zap.Error(err),
				zap.Stringer("user_id", followerID),
				zap.Stringer("followee_id", followeeID),
			)
			response.WriteError(w, http.StatusInternalServerError, msgInternalServer)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// RegisterProtectedRoutes registers Handler's protected routes
func (h *Handler) RegisterProtectedRoutes(r chi.Router) {
	r.Put("/users/{userID}/follow", h.Follow)
	r.Delete("/users/{userID}/follow", h.Unfollow)
}
