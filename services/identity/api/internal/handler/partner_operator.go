package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/model"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/partner"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/service"
)

// PartnerHandler serves the public partner (operator roster) surface. The
// gateway has already authenticated the partner and injected the tenant
// headers; this handler trusts X-Partner-* only, never X-API-Key.
type PartnerHandler struct {
	partners *service.PartnerService
}

func NewPartnerHandler(partners *service.PartnerService) *PartnerHandler {
	return &PartnerHandler{partners: partners}
}

// partnerFrom reads the tenant the gateway injected.
func partnerFrom(c *gin.Context) (model.PartnerContext, bool) {
	company, err1 := strconv.ParseInt(c.GetHeader("X-Partner-Company-Id"), 10, 64)
	campus, err2 := strconv.ParseInt(c.GetHeader("X-Partner-Campus-Id"), 10, 64)
	key, _ := strconv.ParseInt(c.GetHeader("X-Partner-Key-Id"), 10, 64)
	if err1 != nil || err2 != nil || company <= 0 || campus <= 0 {
		return model.PartnerContext{}, false
	}
	return model.PartnerContext{CompanyID: company, CampusID: campus, KeyID: key}, true
}

// partnerAuthChallenge is the challenge the public partner contract documents.
const partnerAuthChallenge = `ApiKey realm="campus-partner"`

// respondPartnerUnauthorized answers a partner request that reached the handler
// without the gateway's tenant headers, using the partner API challenge.
func respondPartnerUnauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", partnerAuthChallenge)
	respondProblem(c, http.StatusUnauthorized, model.ErrCodeUnauthorized, "Missing partner tenant.")
}

// OnboardPartnerOperator handles POST /api/v1/partner/operators.
func (h *PartnerHandler) OnboardPartnerOperator(c *gin.Context) {
	tenant, ok := partnerFrom(c)
	if !ok {
		respondPartnerUnauthorized(c)
		return
	}

	var req partner.OperatorCreateRequest
	if err := bindPartnerJSON(c, &req); err != nil {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, bindDetail(err))
		return
	}

	input, detail := validateOperatorCreate(req)
	if detail != "" {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, detail)
		return
	}

	op, err := h.partners.CreateOperator(c.Request.Context(), tenant, input)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrOperatorEmailConflict):
			respondProblem(c, http.StatusConflict, model.ErrCodeUserAlreadyExists, "An account with this email already exists.")
		case errors.Is(err, model.ErrOperatorInvalid):
			respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "Invalid operator input.")
		default:
			respondProblem(c, http.StatusInternalServerError, model.ErrCodeInternalError, model.MsgInternalError)
		}
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, toPartnerOperator(op))
}

// ListPartnerOperators handles GET /api/v1/partner/operators.
func (h *PartnerHandler) ListPartnerOperators(c *gin.Context) {
	tenant, ok := partnerFrom(c)
	if !ok {
		respondPartnerUnauthorized(c)
		return
	}

	operators, err := h.partners.ListOperators(c.Request.Context(), tenant)
	if err != nil {
		respondProblem(c, http.StatusInternalServerError, model.ErrCodeInternalError, model.MsgInternalError)
		return
	}

	out := make([]partner.Operator, 0, len(operators))
	for i := range operators {
		out = append(out, toPartnerOperator(&operators[i]))
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, out)
}

// UpdatePartnerOperator handles PUT /api/v1/partner/operators/{operatorId}.
func (h *PartnerHandler) UpdatePartnerOperator(c *gin.Context, operatorId int64) {
	tenant, ok := partnerFrom(c)
	if !ok {
		respondPartnerUnauthorized(c)
		return
	}

	var req partner.OperatorUpdateRequest
	if err := bindPartnerJSON(c, &req); err != nil {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, bindDetail(err))
		return
	}

	input, detail := validateOperatorUpdate(req)
	if detail != "" {
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, detail)
		return
	}

	op, err := h.partners.UpdateOperator(c.Request.Context(), tenant, operatorId, input)
	if err != nil {
		if !writeOperatorError(c, err) {
			respondProblem(c, http.StatusInternalServerError, model.ErrCodeInternalError, model.MsgInternalError)
		}
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, toPartnerOperator(op))
}

// OffboardPartnerOperator handles DELETE /api/v1/partner/operators/{operatorId}.
// Per the contract it is idempotent: unknown, already-offboarded, and
// out-of-roster ids all return 204.
func (h *PartnerHandler) OffboardPartnerOperator(c *gin.Context, operatorId int64) {
	tenant, ok := partnerFrom(c)
	if !ok {
		respondPartnerUnauthorized(c)
		return
	}

	if err := h.partners.OffboardOperator(c.Request.Context(), tenant, operatorId); err != nil {
		if !writeOperatorError(c, err) {
			respondProblem(c, http.StatusInternalServerError, model.ErrCodeInternalError, model.MsgInternalError)
		}
		return
	}

	c.Status(http.StatusNoContent)
}

// writeOperatorError maps the shared operator errors to a problem response and
// reports whether it handled the error.
func writeOperatorError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, model.ErrOperatorEmailConflict):
		respondProblem(c, http.StatusConflict, model.ErrCodeUserAlreadyExists, "An account with this email already exists.")
	case errors.Is(err, model.ErrOperatorNotFound):
		respondProblem(c, http.StatusNotFound, "operator_not_found", "Operator not found.")
	case errors.Is(err, model.ErrOperatorInvalid):
		respondProblem(c, http.StatusUnprocessableEntity, model.ErrCodeValidationFailed, "Invalid operator input.")
	default:
		return false
	}
	return true
}

// bindPartnerJSON decodes a partner request body and rejects properties that are
// not in the contract (additionalProperties: false).
func bindPartnerJSON(c *gin.Context, dst any) error {
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	// Reject a second JSON value or trailing garbage.
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("unexpected trailing data")
	}
	return nil
}

// bindDetail keeps the field name for unknown-property errors, which is
// actionable, and stays generic for everything else.
func bindDetail(err error) string {
	if strings.Contains(err.Error(), "unknown field") {
		return err.Error()
	}
	return "Invalid request body"
}

func validateOperatorCreate(req partner.OperatorCreateRequest) (model.OperatorCreateInput, string) {
	var input model.OperatorCreateInput

	firstName, lastName, email, detail := validateOperatorNames(req.FirstName, req.LastName, string(req.Email))
	if detail != "" {
		return input, detail
	}
	input.FirstName = firstName
	input.LastName = lastName
	input.Email = email

	if req.Password == nil || len(*req.Password) < 8 || len(*req.Password) > 72 {
		return input, "password must be between 8 and 72 characters"
	}
	input.Password = *req.Password

	if req.Phone != nil {
		phone, ok := normalizePhone(*req.Phone)
		if !ok {
			return input, "phone must be 1-20 characters"
		}
		input.Phone = &phone
	}
	return input, ""
}

func validateOperatorUpdate(req partner.OperatorUpdateRequest) (model.OperatorUpdateInput, string) {
	var input model.OperatorUpdateInput

	firstName, lastName, email, detail := validateOperatorNames(req.FirstName, req.LastName, string(req.Email))
	if detail != "" {
		return input, detail
	}
	input.FirstName = firstName
	input.LastName = lastName
	input.Email = email

	// Omit or send null to keep the current password.
	if req.Password != nil {
		if len(*req.Password) < 8 || len(*req.Password) > 72 {
			return input, "password must be between 8 and 72 characters"
		}
		input.Password = req.Password
	}

	// Send null to clear the phone number.
	if req.Phone != nil {
		phone, ok := normalizePhone(*req.Phone)
		if !ok {
			return input, "phone must be 1-20 characters"
		}
		input.Phone = &phone
	}
	return input, ""
}

func validateOperatorNames(rawFirst, rawLast, rawEmail string) (firstName, lastName, email, detail string) {
	firstName = strings.TrimSpace(rawFirst)
	lastName = strings.TrimSpace(rawLast)
	if firstName == "" || len(firstName) > 70 {
		return "", "", "", "firstName must be 1-70 characters"
	}
	if lastName == "" || len(lastName) > 70 {
		return "", "", "", "lastName must be 1-70 characters"
	}

	email, ok := normalizeEmail(rawEmail)
	if !ok {
		return "", "", "", "email must be a valid address"
	}
	return firstName, lastName, email, ""
}

// toPartnerOperator maps the domain operator to the generated partner type so
// the wire shape matches openapi.public.yaml.
func toPartnerOperator(op *model.Operator) partner.Operator {
	status := partner.Active
	if op.Status != model.StatusActive {
		status = partner.Inactive
	}
	createdAt := op.CreatedAt
	return partner.Operator{
		Id:        op.ID,
		FirstName: op.FirstName,
		LastName:  op.LastName,
		Email:     openapi_types.Email(op.Email),
		Phone:     op.Phone,
		Status:    status,
		CreatedAt: &createdAt,
	}
}
