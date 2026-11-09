package matchmaking

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/examarena/backend/internal/middleware"
	"github.com/examarena/backend/pkg/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) MatchmakingRoutes(authMW func(http.Handler) http.Handler) chi.Router {
	r := chi.NewRouter()

	r.Use(authMW)
	r.Post("/join", h.JoinQueue)
	r.Delete("/cancel", h.CancelQueue)
	r.Get("/status", h.GetQueueStatus)
	// Backward compatibility under /matchmaking
	r.Post("/challenges/create", h.CreateChallenge)
	r.Post("/challenges/join", h.JoinChallenge)

	return r
}

func (h *Handler) ChallengeRoutes(authMW func(http.Handler) http.Handler) chi.Router {
	r := chi.NewRouter()

	r.Use(authMW)
	r.Post("/create", h.CreateChallenge)
	r.Post("/join", h.JoinChallenge)
	r.Get("/{id}", h.GetChallenge)
	r.Get("/code/{code}", h.GetChallengeByCode)

	return r
}

func (h *Handler) Routes(authMW func(http.Handler) http.Handler) chi.Router {
	return h.MatchmakingRoutes(authMW)
}

func (h *Handler) JoinQueue(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing user identity")
		return
	}

	var req JoinQueueRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		req.GameMode = "QUICK_DUEL"
	}

	ticket, err := h.service.JoinQueue(r.Context(), userID, req)
	if err != nil {
		if errors.Is(err, ErrNoActiveExam) {
			response.Error(w, http.StatusBadRequest, "NO_ACTIVE_EXAM", err.Error())
			return
		}
		if errors.Is(err, ErrAlreadyQueued) {
			response.Error(w, http.StatusConflict, "ALREADY_QUEUED", err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, ticket)
}

func (h *Handler) CancelQueue(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing user identity")
		return
	}

	if err := h.service.CancelQueue(r.Context(), userID); err != nil {
		response.Error(w, http.StatusBadRequest, "NOT_QUEUED", "User was not in queue")
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "CANCELLED"})
}

func (h *Handler) GetQueueStatus(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing user identity")
		return
	}

	status, err := h.service.GetQueueStatus(r.Context(), userID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, status)
}

func (h *Handler) CreateChallenge(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing user identity")
		return
	}

	var req CreateChallengeRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	res, err := h.service.CreateChallenge(r.Context(), userID, req)
	if err != nil {
		if errors.Is(err, ErrNoActiveExam) {
			response.Error(w, http.StatusBadRequest, "NO_ACTIVE_EXAM", err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusCreated, res)
}

func (h *Handler) JoinChallenge(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing user identity")
		return
	}

	var req JoinChallengeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed request body")
		return
	}

	battleID, err := h.service.JoinChallenge(r.Context(), userID, req)
	if err != nil {
		if errors.Is(err, ErrChallengeNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		if errors.Is(err, ErrExamMismatchChallenge) {
			response.Error(w, http.StatusBadRequest, "EXAM_MISMATCH", err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"status":    "MATCHED",
		"battle_id": battleID,
	})
}

func (h *Handler) GetChallenge(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	challengeID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid challenge ID format")
		return
	}

	res, err := h.service.GetChallenge(r.Context(), challengeID)
	if err != nil {
		if errors.Is(err, ErrChallengeNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, res)
}

func (h *Handler) GetChallengeByCode(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if strings.TrimSpace(code) == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_CODE", "Missing invite code")
		return
	}

	res, err := h.service.GetChallengeByCode(r.Context(), code)
	if err != nil {
		if errors.Is(err, ErrChallengeNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, res)
}


