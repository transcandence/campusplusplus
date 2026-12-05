// Package handler provides functionality for handler.
package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/platform/go/auth"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/model"
)

var allowedUserSorts = map[string]bool{
	"created_at": true, "updated_at": true, "email": true,
	"first_name": true, "last_name": true, "role": true, "status": true,
}
var allowedUserOrders = map[string]bool{"asc": true, "desc": true}

type usersPageResponse struct {
	Data []model.UserAdminView `json:"data"`
	Meta usersPageMeta         `json:"meta"`
}

type usersPageMeta struct {
	Page       int `json:"page"`
	PageSize   int `json:"pageSize"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}

// requireAdmin enforces the admin role against the current DB state (not the
// JWT role claim, which can be stale after a demotion/suspension) and returns
// the caller's user id.
func (h *AuthHandler) requireAdmin(c *gin.Context) (int64, bool) {
	userIDVal, _ := c.Get("userID")
	userID, _ := userIDVal.(int64)
	if userID == 0 {
		respondProblem(c, http.StatusUnauthorized, model.ErrCodeUnauthorized, model.MsgUnauthorized)
		return 0, false
	}
	view, err := h.authService.FindAdminByID(c.Request.Context(), userID)
	if err != nil || view.Role != model.RoleAdmin || view.Status != model.StatusActive {
		respondProblem(c, http.StatusForbidden, model.ErrCodeForbidden, "Admin role required")
		return 0, false
	}
	return userID, true
}

// respondServiceError maps service errors to Problem responses.
func respondServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrForbidden):
		respondProblem(c, http.StatusForbidden, model.ErrCodeForbidden, "Admin role required")
	case errors.Is(err, model.ErrCannotModifySelf):
		respondProblem(c, http.StatusForbidden, model.ErrCodeCannotModifySelf, "You cannot delete, suspend, or demote your own account")
	case errors.Is(err, model.ErrLastAdmin):
		respondProblem(c, http.StatusForbidden, model.ErrCodeLastAdmin, "The last active administrator cannot be removed or demoted")
	case errors.Is(err, model.ErrUserNotFound):
		respondProblem(c, http.StatusNotFound, model.ErrCodeUserNotFound, model.MsgUserNotFound)
	case errors.Is(err, model.ErrUserAlreadyExists):
		respondProblem(c, http.StatusConflict, model.ErrCodeUserAlreadyExists, "An account with this email or phone already exists")
	case errors.Is(err, model.ErrInvalidRole):
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeInvalidRole, "Invalid role or workerRole combination")
	case errors.Is(err, model.ErrEmailRequired):
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "Email is required")
	case errors.Is(err, model.ErrInvalidInput):
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "Invalid input")
	default:
		respondProblem(c, http.StatusInternalServerError, model.ErrCodeInternalError, model.MsgInternalError)
	}
}

func (h *AuthHandler) ListUsers(c *gin.Context, params ListUsersParams) {
	if _, ok := h.requireAdmin(c); !ok {
		return
	}
	if params.Page != nil && *params.Page < 1 {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "page must be >= 1")
		return
	}
	if params.PageSize != nil && (*params.PageSize < 1 || *params.PageSize > 100) {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "pageSize must be between 1 and 100")
		return
	}
	if params.Sort != nil && !allowedUserSorts[string(*params.Sort)] {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "invalid sort column")
		return
	}
	if params.Order != nil && !allowedUserOrders[string(*params.Order)] {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "invalid order")
		return
	}
	if params.Role != nil && !model.Role(*params.Role).Valid() {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "invalid role filter")
		return
	}
	if params.Status != nil && !model.Status(*params.Status).Valid() {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "invalid status filter")
		return
	}
	if params.Campus != nil && *params.Campus != "" && !model.CampusCode(strings.ToLower(strings.TrimSpace(*params.Campus))).Valid() {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "invalid campus filter")
		return
	}
	// Normalize the campus code to lowercase so the filter matches stored codes
	// (campuses are stored lowercase; a case-variant input would otherwise
	// silently return an empty page).
	var campusFilter *string
	if params.Campus != nil && *params.Campus != "" {
		norm := strings.ToLower(strings.TrimSpace(*params.Campus))
		campusFilter = &norm
	}

	f := model.ListUsersFilter{}
	if params.Q != nil {
		f.Q = *params.Q
	}
	if params.Role != nil {
		r := model.Role(*params.Role)
		f.Role = &r
	}
	if params.Status != nil {
		s := model.Status(*params.Status)
		f.Status = &s
	}
	if campusFilter != nil {
		f.Campus = campusFilter
	}

	page := 1
	if params.Page != nil {
		page = *params.Page
	}
	pageSize := 20
	if params.PageSize != nil {
		pageSize = *params.PageSize
	}
	f.Page = page
	f.PageSize = pageSize
	if params.Sort != nil {
		f.Sort = string(*params.Sort)
	}
	if params.Order != nil {
		f.Order = string(*params.Order)
	}

	users, total, err := h.authService.ListUsers(c.Request.Context(), model.RoleAdmin, f)
	if err != nil {
		respondServiceError(c, err)
		return
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}

	c.JSON(http.StatusOK, usersPageResponse{
		Data: users,
		Meta: usersPageMeta{Page: page, PageSize: pageSize, Total: total, TotalPages: totalPages},
	})
}

func (h *AuthHandler) CreateUser(c *gin.Context) {
	if _, ok := h.requireAdmin(c); !ok {
		return
	}
	var req AdminCreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, model.MsgInvalidBody)
		return
	}
	if !validFullName(req.FullName) {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "fullName must be 1-150 characters, with each word at most 30 characters")
		return
	}
	email, ok := normalizeEmail(string(req.Email))
	if !ok {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "Email is required and must be valid")
		return
	}
	if req.Password == nil || *req.Password == "" {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "Password is required")
		return
	}
	if len(*req.Password) < 8 || len(*req.Password) > 72 {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "Password must be between 8 and 72 characters")
		return
	}

	campusCode := "rabat"
	if req.Campus != nil && *req.Campus != "" {
		campusCode = *req.Campus
	}
	campusID, err := h.authService.ResolveCampusID(c.Request.Context(), campusCode)
	if err != nil {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "Invalid campus code")
		return
	}

	if !model.Role(req.Role).Valid() {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "role must be one of: student, staff, admin, guest, worker")
		return
	}

	input := model.AdminCreateUserInput{
		FullName: req.FullName,
		Email:    email,
		Password: *req.Password,
		Role:     model.Role(req.Role),
		CampusID: campusID,
	}
	if req.Phone != nil {
		p, ok := normalizePhone(*req.Phone)
		if !ok {
			respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "Phone must be 1-20 characters")
			return
		}
		input.Phone = &p
	}
	if req.Gender != nil {
		if !validGender(string(*req.Gender)) {
			respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "Gender must be one of: male, female, other")
			return
		}
		g := string(*req.Gender)
		input.Gender = &g
	}
	if req.Affiliation != nil {
		a := model.Affiliation(*req.Affiliation)
		if !a.Valid() {
			respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "affiliation must be one of: 1337, ABS, FGSES, SHBM, SAS, CC, AEM, um6p")
			return
		}
		input.Affiliation = a
	}
	if req.WorkerRole != nil {
		wr := auth.WorkerRole(*req.WorkerRole)
		input.WorkerRole = &wr
	}
	if req.Status != nil {
		s := model.Status(*req.Status)
		if !s.Valid() {
			respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "status must be one of: pending_verification, active, suspended")
			return
		}
		input.Status = s
	}

	view, err := h.authService.CreateUser(c.Request.Context(), model.RoleAdmin, input)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, view)
}

func (h *AuthHandler) GetUserById(c *gin.Context, userId int64) {
	if _, ok := h.requireAdmin(c); !ok {
		return
	}
	view, err := h.authService.GetUser(c.Request.Context(), model.RoleAdmin, userId)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *AuthHandler) UpdateUser(c *gin.Context, userId int64) {
	actorID, ok := h.requireAdmin(c)
	if !ok {
		return
	}
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		respondProblem(c, http.StatusBadRequest, model.ErrCodeValidationFailed, "Could not read request body")
		return
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, model.MsgInvalidBody)
		return
	}
	var req AdminUpdateUserRequest
	if err := json.Unmarshal(body, &req); err != nil {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, model.MsgInvalidBody)
		return
	}
	input, err := h.buildUpdateInput(c, req, raw)
	if err != nil {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, err.Error())
		return
	}
	view, err := h.authService.UpdateUser(c.Request.Context(), actorID, model.RoleAdmin, userId, input)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *AuthHandler) DeleteUser(c *gin.Context, userId int64) {
	actorID, ok := h.requireAdmin(c)
	if !ok {
		return
	}
	if err := h.authService.DeleteUser(c.Request.Context(), actorID, model.RoleAdmin, userId); err != nil {
		respondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// buildUpdateInput maps the request to an AdminUpdateUserInput, resolving the
// campus code and validating each provided field. raw is used to detect
// explicit nulls for nullable fields (phone, gender, workerRole).
func (h *AuthHandler) buildUpdateInput(c *gin.Context, req AdminUpdateUserRequest, raw map[string]json.RawMessage) (model.AdminUpdateUserInput, error) {
	var input model.AdminUpdateUserInput
	if req.FirstName != nil {
		if strings.TrimSpace(*req.FirstName) == "" || len(*req.FirstName) > 30 {
			return input, errors.New("firstName must be 1-30 characters")
		}
		input.FirstName = req.FirstName
	}
	if req.LastName != nil {
		if strings.TrimSpace(*req.LastName) == "" || len(*req.LastName) > 30 {
			return input, errors.New("lastName must be 1-30 characters")
		}
		input.LastName = req.LastName
	}
	if req.Email != nil {
		email, ok := normalizeEmail(string(*req.Email))
		if !ok {
			return input, errors.New("email must be valid")
		}
		input.Email = &email
	}
	if _, present := raw["phone"]; present {
		input.PhoneSet = true
		if req.Phone != nil {
			p, ok := normalizePhone(*req.Phone)
			if !ok {
				return input, errors.New("phone must be 1-20 characters")
			}
			input.Phone = &p
		}
	}
	if _, present := raw["gender"]; present {
		input.GenderSet = true
		if req.Gender != nil {
			if !validGender(string(*req.Gender)) {
				return input, errors.New("gender must be one of: male, female, other")
			}
			g := string(*req.Gender)
			input.Gender = &g
		}
	}
	if req.Affiliation != nil {
		a := model.Affiliation(*req.Affiliation)
		if !a.Valid() {
			return input, errors.New("affiliation must be one of: 1337, ABS, FGSES, SHBM, SAS, CC, AEM, um6p")
		}
		input.Affiliation = &a
	}
	if req.Campus != nil {
		id, err := h.authService.ResolveCampusID(c.Request.Context(), *req.Campus)
		if err != nil {
			return input, errors.New("invalid campus code")
		}
		input.CampusID = &id
	}
	if req.Role != nil {
		r := model.Role(*req.Role)
		if !r.Valid() {
			return input, errors.New("role must be one of: student, staff, admin, guest, worker")
		}
		input.Role = &r
	}
	if _, present := raw["workerRole"]; present {
		input.WorkerRoleSet = true
		if req.WorkerRole != nil {
			wr := auth.WorkerRole(*req.WorkerRole)
			input.WorkerRole = &wr
		}
	}
	if req.Status != nil {
		s := model.Status(*req.Status)
		if !s.Valid() {
			return input, errors.New("status must be one of: pending_verification, active, suspended")
		}
		input.Status = &s
	}
	return input, nil
}
