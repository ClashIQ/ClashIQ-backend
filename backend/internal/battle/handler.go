package battle

import (
	"errors"
	"net/http"
	"strconv"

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
	r.Get("/{id}", h.GetBattle)
	r.Get("/history", h.GetBattleHistory)

	return r
}

func (h *Handler) GetBattle(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	battleID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Battle ID must be a valid UUID")
		return
	}

	b, err := h.service.GetBattleDetails(r.Context(), battleID)
	if err != nil {
		if errors.Is(err, ErrBattleNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Battle record not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, b)
}

func (h *Handler) GetBattleHistory(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing user identity")
		return
	}

	limit := 20
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	offset := 0
	if offsetStr := r.URL.Query().Get("offset"); offsetStr != "" {
		if o, err := strconv.Atoi(offsetStr); err == nil && o >= 0 {
			offset = o
		}
	}

	history, err := h.service.GetBattleHistory(r.Context(), userID, limit, offset)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, history)
}

