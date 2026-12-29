package user_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anthonymartz17/thinkmartz_backend/internal/transport/http/middleware"
	"github.com/anthonymartz17/thinkmartz_backend/internal/user"
	"github.com/anthonymartz17/thinkmartz_backend/internal/user/mocks"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

func TestHandler_Follow(t *testing.T) {
	t.Run("invalid user id", func(t *testing.T) {
		// arrange
		h, _ := newTestHandler(t)
		req := newFollowRequest("not-a-uuid")
		w := httptest.NewRecorder()

		// act
		h.Follow(w, req)

		// assert
		assert.Equal(t, http.StatusBadRequest, w.Result().StatusCode)
		assert.JSONEq(t, `{"error":"invalid user id"}`, w.Body.String())
	})

	t.Run("unable to extract user id from context", func(t *testing.T) {
		// arrange
		h, _ := newTestHandler(t)
		req := newFollowRequest(uuid.New().String())
		w := httptest.NewRecorder()

		// act
		h.Follow(w, req)

		// assert
		assert.Equal(t, http.StatusInternalServerError, w.Result().StatusCode)
		assert.JSONEq(t, `{"error":"internal server error"}`, w.Body.String())
	})

	t.Run("self-follow", func(t *testing.T) {
		// arrange
		h, mockSvc := newTestHandler(t)
		followeeID := uuid.New()
		followerID := uuid.New()
		mockSvc.EXPECT().
			Follow(gomock.Any(), user.Follow{FollowerID: followerID, FolloweeID: followeeID}).
			Return(user.ErrSelfFollow)

		req := newFollowRequest(followeeID.String())
		req = req.WithContext(middleware.ContextWithUserID(req.Context(), followerID))
		w := httptest.NewRecorder()

		// act
		h.Follow(w, req)

		// assert
		assert.Equal(t, http.StatusBadRequest, w.Result().StatusCode)
		assert.JSONEq(t, `{"error":"cannot follow yourself"}`, w.Body.String())
	})

	t.Run("followee not found", func(t *testing.T) {
		// arrange
		h, mockSvc := newTestHandler(t)
		followeeID := uuid.New()
		followerID := uuid.New()
		mockSvc.EXPECT().
			Follow(gomock.Any(), user.Follow{FollowerID: followerID, FolloweeID: followeeID}).
			Return(user.ErrUserNotFound)

		req := newFollowRequest(followeeID.String())
		req = req.WithContext(middleware.ContextWithUserID(req.Context(), followerID))
		w := httptest.NewRecorder()

		// act
		h.Follow(w, req)

		// assert
		assert.Equal(t, http.StatusNotFound, w.Result().StatusCode)
		assert.JSONEq(t, `{"error":"user not found"}`, w.Body.String())
	})

	t.Run("service error", func(t *testing.T) {
		// arrange
		h, mockSvc := newTestHandler(t)
		followeeID := uuid.New()
		followerID := uuid.New()
		mockSvc.EXPECT().
			Follow(gomock.Any(), user.Follow{FollowerID: followerID, FolloweeID: followeeID}).
			Return(assert.AnError)

		req := newFollowRequest(followeeID.String())
		req = req.WithContext(middleware.ContextWithUserID(req.Context(), followerID))
		w := httptest.NewRecorder()

		// act
		h.Follow(w, req)

		// assert
		assert.Equal(t, http.StatusInternalServerError, w.Result().StatusCode)
		assert.JSONEq(t, `{"error":"internal server error"}`, w.Body.String())
	})

	t.Run("success", func(t *testing.T) {
		// arrange
		h, mockSvc := newTestHandler(t)
		followeeID := uuid.New()
		followerID := uuid.New()
		mockSvc.EXPECT().
			Follow(gomock.Any(), user.Follow{FollowerID: followerID, FolloweeID: followeeID}).
			Return(nil)

		req := newFollowRequest(followeeID.String())
		req = req.WithContext(middleware.ContextWithUserID(req.Context(), followerID))
		w := httptest.NewRecorder()

		// act
		h.Follow(w, req)

		// assert
		resp := w.Result()
		assert.Equal(t, http.StatusNoContent, resp.StatusCode)
		assert.Zero(t, w.Body.Len(), "204 response should have no body")
	})
}

func TestHandler_Unfollow(t *testing.T) {
	t.Run("invalid user id", func(t *testing.T) {
		// arrange
		h, _ := newTestHandler(t)
		req := newUnfollowRequest("not-a-uuid")
		w := httptest.NewRecorder()

		// act
		h.Unfollow(w, req)

		// assert
		assert.Equal(t, http.StatusBadRequest, w.Result().StatusCode)
		assert.JSONEq(t, `{"error":"invalid user id"}`, w.Body.String())
	})

	t.Run("unable to extract user id from context", func(t *testing.T) {
		// arrange
		h, _ := newTestHandler(t)
		req := newUnfollowRequest(uuid.New().String())
		w := httptest.NewRecorder()

		// act
		h.Unfollow(w, req)

		// assert
		assert.Equal(t, http.StatusInternalServerError, w.Result().StatusCode)
		assert.JSONEq(t, `{"error":"internal server error"}`, w.Body.String())
	})

	t.Run("self-unfollow", func(t *testing.T) {
		// arrange
		h, mockSvc := newTestHandler(t)
		followeeID := uuid.New()
		followerID := uuid.New()
		mockSvc.EXPECT().
			Unfollow(gomock.Any(), user.Follow{FollowerID: followerID, FolloweeID: followeeID}).
			Return(user.ErrSelfFollow)

		req := newUnfollowRequest(followeeID.String())
		req = req.WithContext(middleware.ContextWithUserID(req.Context(), followerID))
		w := httptest.NewRecorder()

		// act
		h.Unfollow(w, req)

		// assert
		assert.Equal(t, http.StatusBadRequest, w.Result().StatusCode)
		assert.JSONEq(t, `{"error":"cannot unfollow yourself"}`, w.Body.String())
	})

	t.Run("followee not found", func(t *testing.T) {
		// arrange
		h, mockSvc := newTestHandler(t)
		followeeID := uuid.New()
		followerID := uuid.New()
		mockSvc.EXPECT().
			Unfollow(gomock.Any(), user.Follow{FollowerID: followerID, FolloweeID: followeeID}).
			Return(user.ErrUserNotFound)

		req := newUnfollowRequest(followeeID.String())
		req = req.WithContext(middleware.ContextWithUserID(req.Context(), followerID))
		w := httptest.NewRecorder()

		// act
		h.Unfollow(w, req)

		// assert
		assert.Equal(t, http.StatusNotFound, w.Result().StatusCode)
		assert.JSONEq(t, `{"error":"user not found"}`, w.Body.String())
	})

	t.Run("service error", func(t *testing.T) {
		// arrange
		h, mockSvc := newTestHandler(t)
		followeeID := uuid.New()
		followerID := uuid.New()
		mockSvc.EXPECT().
			Unfollow(gomock.Any(), user.Follow{FollowerID: followerID, FolloweeID: followeeID}).
			Return(assert.AnError)

		req := newUnfollowRequest(followeeID.String())
		req = req.WithContext(middleware.ContextWithUserID(req.Context(), followerID))
		w := httptest.NewRecorder()

		// act
		h.Unfollow(w, req)

		// assert
		assert.Equal(t, http.StatusInternalServerError, w.Result().StatusCode)
		assert.JSONEq(t, `{"error":"internal server error"}`, w.Body.String())
	})

	t.Run("success", func(t *testing.T) {
		// arrange
		h, mockSvc := newTestHandler(t)
		followeeID := uuid.New()
		followerID := uuid.New()
		mockSvc.EXPECT().
			Unfollow(gomock.Any(), user.Follow{FollowerID: followerID, FolloweeID: followeeID}).
			Return(nil)

		req := newUnfollowRequest(followeeID.String())
		req = req.WithContext(middleware.ContextWithUserID(req.Context(), followerID))
		w := httptest.NewRecorder()

		// act
		h.Unfollow(w, req)

		// assert
		resp := w.Result()
		assert.Equal(t, http.StatusNoContent, resp.StatusCode)
		assert.Zero(t, w.Body.Len(), "204 response should have no body")
	})
}

func newFollowRequest(userIDParam string) *http.Request {
	return newUserRouteRequest(http.MethodPut, userIDParam)
}

func newUnfollowRequest(userIDParam string) *http.Request {
	return newUserRouteRequest(http.MethodDelete, userIDParam)
}

// newUserRouteRequest builds a /users/{userID}/follow request with the chi
// URL param already populated, since handlers are called directly rather
// than through a router.
func newUserRouteRequest(method, userIDParam string) *http.Request {
	req := httptest.NewRequest(method, "/users/"+userIDParam+"/follow", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("userID", userIDParam)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func newTestHandler(t *testing.T) (*user.Handler, *mocks.MockService) {
	t.Helper()
	ctrl := gomock.NewController(t)
	mockSvc := mocks.NewMockService(ctrl)
	h := user.NewHandler(mockSvc, zap.NewNop())
	return h, mockSvc
}
