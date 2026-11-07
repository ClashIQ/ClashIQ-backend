package auth

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/examarena/backend/pkg/googleauth"
	"github.com/examarena/backend/pkg/response"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	// Standard Email + Password
	r.Post("/register", h.Register)
	r.Post("/login", h.Login)
	r.Post("/refresh", h.Refresh)
	r.Post("/logout", h.Logout)

	// Free Email OTP Verification
	r.Post("/email/send-otp", h.SendEmailOTP)
	r.Post("/email/verify-otp", h.VerifyEmailOTP)

	// Free Google OAuth Sign-In
	r.Post("/google", h.GoogleSignIn)

	return r
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed JSON request body")
		return
	}

	res, err := h.service.Register(r.Context(), req)
	if err != nil {
		if errors.Is(err, ErrUserAlreadyExists) {
			response.Error(w, http.StatusConflict, "USER_EXISTS", err.Error())
			return
		}
		if errors.Is(err, ErrWeakPassword) || errors.Is(err, ErrInvalidEmail) {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusCreated, res)
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed JSON request body")
		return
	}

	res, err := h.service.Login(r.Context(), req)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			response.Error(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", err.Error())
			return
		}
		response.Error(w, http.StatusBadRequest, "LOGIN_FAILED", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, res)
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed JSON request body")
		return
	}

	tokens, err := h.service.Refresh(r.Context(), req)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "Invalid, expired, or revoked refresh token")
		return
	}

	response.JSON(w, http.StatusOK, tokens)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req LogoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed JSON request body")
		return
	}

	_ = h.service.Logout(r.Context(), req)
	response.JSON(w, http.StatusOK, map[string]string{"message": "Logged out successfully"})
}

// -----------------------------------------------------------------------------
// Email OTP Handlers
// -----------------------------------------------------------------------------

func (h *Handler) SendEmailOTP(w http.ResponseWriter, r *http.Request) {
	var req SendEmailOTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed JSON request body")
		return
	}

	res, err := h.service.SendEmailOTP(r.Context(), req.Email)
	if err != nil {
		if errors.Is(err, ErrInvalidEmail) {
			response.Error(w, http.StatusBadRequest, "INVALID_EMAIL", err.Error())
			return
		}
		if errors.Is(err, ErrOTPCooldownActive) {
			response.Error(w, http.StatusTooManyRequests, "OTP_COOLDOWN", err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, res)
}

func (h *Handler) VerifyEmailOTP(w http.ResponseWriter, r *http.Request) {
	var req VerifyEmailOTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed JSON request body")
		return
	}

	if err := h.service.VerifyEmailOTP(r.Context(), req); err != nil {
		if errors.Is(err, ErrInvalidOTP) {
			response.Error(w, http.StatusBadRequest, "INVALID_OTP", "Invalid verification code")
			return
		}
		if errors.Is(err, ErrOTPNotFound) {
			response.Error(w, http.StatusNotFound, "OTP_EXPIRED", "Verification code expired or not found")
			return
		}
		if errors.Is(err, ErrOTPAttemptsExceeded) {
			response.Error(w, http.StatusTooManyRequests, "MAX_ATTEMPTS", err.Error())
			return
		}
		if errors.Is(err, ErrUserNotFound) {
			response.Error(w, http.StatusNotFound, "USER_NOT_FOUND", "No user found with this email")
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"message":           "Email verified successfully",
		"is_email_verified": true,
	})
}

// -----------------------------------------------------------------------------
// Google Sign-In Handler
// -----------------------------------------------------------------------------

func (h *Handler) GoogleSignIn(w http.ResponseWriter, r *http.Request) {
	var req GoogleAuthRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed JSON request body")
		return
	}

	res, err := h.service.GoogleSignIn(r.Context(), req)
	if err != nil {
		if errors.Is(err, googleauth.ErrInvalidGoogleToken) || errors.Is(err, googleauth.ErrInvalidAudience) {
			response.Error(w, http.StatusUnauthorized, "INVALID_GOOGLE_TOKEN", err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, res)
}
