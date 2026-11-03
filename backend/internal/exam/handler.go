package exam

import (
	"errors"
	"net/http"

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

	r.Get("/", h.ListExams)
	r.Get("/{id}", h.GetExamByID)
	r.Get("/{id}/subjects", h.GetExamSubjects)
	r.Get("/{id}/sections", h.GetExamSections)

	return r
}

func (h *Handler) ListExams(w http.ResponseWriter, r *http.Request) {
	grouped, err := h.service.ListExamsGrouped(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, grouped)
}

func (h *Handler) GetExamByID(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Exam ID must be a valid UUID")
		return
	}

	exam, err := h.service.GetExamByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrExamNotFound) {
			response.Error(w, http.StatusNotFound, "EXAM_NOT_FOUND", "Exam not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, exam)
}

func (h *Handler) GetExamSubjects(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Exam ID must be a valid UUID")
		return
	}

	subjects, err := h.service.GetExamSubjects(r.Context(), id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, subjects)
}

func (h *Handler) GetExamSections(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Exam ID must be a valid UUID")
		return
	}

	sections, err := h.service.GetExamSections(r.Context(), id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, sections)
}

