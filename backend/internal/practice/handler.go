package practice

import (
	"encoding/json"
	"errors"
	"net/http"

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

func (h *Handler) Routes(authMW func(http.Handler) http.Handler) chi.Router {
	r := chi.NewRouter()

	r.Use(authMW)
	r.Post("/start", h.StartSession)
	r.Get("/{id}/next", h.GetNextQuestion)
	r.Post("/{id}/answer", h.SubmitAnswer)
	r.Post("/{id}/complete", h.CompleteSession)

	return r
}

func (h *Handler) StartSession(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing user identity")
		return
	}

	var req StartPracticeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed request body")
		return
	}

	session, err := h.service.StartSession(r.Context(), userID, req)
	if err != nil {
		if errors.Is(err, ErrNoQuestionsAvailable) {
			response.Error(w, http.StatusNotFound, "NO_QUESTIONS", err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusCreated, session)
}

func (h *Handler) GetNextQuestion(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	sessionID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Session ID must be a valid UUID")
		return
	}

	res, err := h.service.GetNextQuestion(r.Context(), sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			response.Error(w, http.StatusNotFound, "SESSION_NOT_FOUND", "Session not found")
			return
		}
		if errors.Is(err, ErrSessionFinished) {
			response.JSON(w, http.StatusOK, map[string]interface{}{"finished": true, "message": "All questions completed in this practice session"})
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, res)
}

func (h *Handler) SubmitAnswer(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	sessionID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Session ID must be a valid UUID")
		return
	}

	var req SubmitAnswerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed request body")
		return
	}

	res, err := h.service.SubmitAnswer(r.Context(), sessionID, req)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, res)
}

func (h *Handler) CompleteSession(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing user identity")
		return
	}

	idStr := chi.URLParam(r, "id")
	sessionID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Session ID must be a valid UUID")
		return
	}

	summary, err := h.service.CompleteSession(r.Context(), sessionID, userID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, summary)
}
