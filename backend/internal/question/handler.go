package question

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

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

func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	r.Post("/", h.CreateQuestion)
	r.Get("/", h.ListQuestions)
	r.Get("/{id}", h.GetQuestion)
	r.Post("/bulk-import", h.BulkImport)
	r.Patch("/{id}/publish", h.PublishQuestion)
	r.Patch("/{id}/archive", h.ArchiveQuestion)

	return r
}

func (h *Handler) CreateQuestion(w http.ResponseWriter, r *http.Request) {
	var req CreateQuestionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed request body")
		return
	}

	q, err := h.service.CreateQuestion(r.Context(), req)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusCreated, q)
}

func (h *Handler) GetQuestion(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Question ID must be a valid UUID")
		return
	}

	q, err := h.service.GetQuestion(r.Context(), id, true)
	if err != nil {
		if errors.Is(err, ErrQuestionNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Question not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, q)
}

func (h *Handler) ListQuestions(w http.ResponseWriter, r *http.Request) {
	filter := QuestionFilter{
		Limit:  20,
		Offset: 0,
	}

	if examIDStr := r.URL.Query().Get("exam_id"); examIDStr != "" {
		if examID, err := uuid.Parse(examIDStr); err == nil {
			filter.ExamID = &examID
		}
	}

	if diff := r.URL.Query().Get("difficulty"); diff != "" {
		filter.Difficulty = &diff
	}

	if status := r.URL.Query().Get("status"); status != "" {
		filter.Status = &status
	}

	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			filter.Limit = l
		}
	}

	questions, total, err := h.service.ListQuestions(r.Context(), filter, true)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	page := (filter.Offset / filter.Limit) + 1
	response.Paginated(w, http.StatusOK, questions, page, filter.Limit, total)
}

func (h *Handler) BulkImport(w http.ResponseWriter, r *http.Request) {
	var items []BulkImportItem
	if err := json.NewDecoder(r.Body).Decode(&items); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed JSON array for bulk import")
		return
	}

	res, err := h.service.BulkImport(r.Context(), items)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "IMPORT_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, res)
}

func (h *Handler) PublishQuestion(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Question ID must be a valid UUID")
		return
	}

	if err := h.service.PublishQuestion(r.Context(), id); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Question published successfully"})
}

func (h *Handler) ArchiveQuestion(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Question ID must be a valid UUID")
		return
	}

	if err := h.service.ArchiveQuestion(r.Context(), id); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Question archived successfully"})
}

