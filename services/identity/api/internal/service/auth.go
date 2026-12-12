// Package service implements the core identity business logic, including
// user authentication, session management, and JWT token issuance.
package service

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/google/uuid"
	"github.com/transcandence/campusplusplus/platform/go/auth"

	"github.com/transcandence/campusplusplus/services/identity/api/internal/mailer"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/model"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/repository"
)

const dummyPasswordHash = "$2a$10$bbfaQX9WtacVTSLAMdyDdeYO9RB/tjkBmnoYd.G9fsNPUVau.P8v."

type UserRepository interface {
	CheckEmailOrPhoneExists(ctx context.Context, email, phoneNumber *string) (bool, error)
	CreateUserWithOutbox(ctx context.Context, user model.User, eventPayload []byte) (int64, error)
	FindByEmail(ctx context.Context, email string) (*model.User, error)
	FindByID(ctx context.Context, id int64) (*model.User, error)
	GetAuthState(ctx context.Context, id int64) (model.Role, model.Status, bool, error)
	FindMeByID(ctx context.Context, userID int64) (*model.UserMe, error)
	FindCampusIDByCode(ctx context.Context, code model.CampusCode) (int64, error)
	UpdateMe(ctx context.Context, userID int64, input model.UpdateMeInput) (*model.UserMe, error)
	ListUsers(ctx context.Context, f model.ListUsersFilter) ([]model.UserAdminView, int, error)
	FindAdminByID(ctx context.Context, id int64) (*model.UserAdminView, error)
	UpdateUserByAdmin(ctx context.Context, id int64, input model.AdminUpdateUserInput, guard model.AdminGuard) (*model.UserAdminView, error)
	SoftDeleteUser(ctx context.Context, id int64, guard model.AdminGuard) (bool, error)
}

type SessionRepository interface {
	Create(ctx context.Context, s *model.Session) error
	CreateWithLimit(ctx context.Context, s *model.Session, maxActive int) error
	FindByTokenHash(ctx context.Context, tokenHash []byte) (*model.Session, error)
	Rotate(ctx context.Context, oldSessionID int64, newSession *model.Session) error
	RevokeByID(ctx context.Context, sessionID int64) error
	RevokeByIDForUser(ctx context.Context, userID, sessionID int64) (bool, error)
	RevokeAllByUserID(ctx context.Context, userID int64) error
	RevokeFamily(ctx context.Context, familyID uuid.UUID) error
	ListActiveByUserID(ctx context.Context, userID int64) ([]model.SessionSummary, error)
}

type EmailVerificationRepository interface {
	FindPendingStudentByEmail(ctx context.Context, email string) (*repository.PendingRegistration, error)
	CreatePendingStudentWithVerification(ctx context.Context, user model.User, tokenHash []byte, expiresAt time.Time, userCreatedPayload, verificationPayload []byte) (int64, error)
	ReplacePendingStudentRegistration(ctx context.Context, userID int64, user model.User, tokenHash []byte, expiresAt time.Time, cooldown time.Duration, dailyCap int, verificationPayload []byte) error
	GetVerificationStateByTokenHash(ctx context.Context, tokenHash []byte) (*model.EmailVerificationState, error)
	ConsumeVerificationTokenAndActivateStudent(ctx context.Context, tokenID int64, userID int64, now time.Time) error
	RotateResendVerificationToken(ctx context.Context, email string, tokenHash []byte, expiresAt time.Time, cooldown time.Duration, dailyCap int, verificationPayload []byte) (bool, error)
	DeleteExpiredPendingStudentsWithTokens(ctx context.Context, now time.Time) (int, error)
}

type AuthService struct {
	userRepo          UserRepository
	sessionRepo       SessionRepository
	evRepo            EmailVerificationRepository
	privateKey        *rsa.PrivateKey
	accessTTL         time.Duration
	refreshTTL        time.Duration
	maxActiveSessions int

	emailDispatcher           *EmailDispatcher
	emailVerificationTTL      time.Duration
	emailVerificationCooldown time.Duration
	emailVerificationDailyCap int
	appVerifyEmailURL         string
}

func NewAuthService(
	userRepo UserRepository,
	sessionRepo SessionRepository,
	evRepo EmailVerificationRepository,
	privateKey *rsa.PrivateKey,
	accessTTL time.Duration,
	refreshTTL time.Duration,
	maxActiveSessions int,
	emailDispatcher *EmailDispatcher,
	emailVerificationTTL time.Duration,
	emailVerificationCooldown time.Duration,
	emailVerificationDailyCap int,
	appVerifyEmailURL string,
) *AuthService {
	return &AuthService{
		userRepo:                  userRepo,
		sessionRepo:               sessionRepo,
		evRepo:                    evRepo,
		privateKey:                privateKey,
		accessTTL:                 accessTTL,
		refreshTTL:                refreshTTL,
		maxActiveSessions:         maxActiveSessions,
		emailDispatcher:           emailDispatcher,
		emailVerificationTTL:      emailVerificationTTL,
		emailVerificationCooldown: emailVerificationCooldown,
		emailVerificationDailyCap: emailVerificationDailyCap,
		appVerifyEmailURL:         appVerifyEmailURL,
	}
}

type TokenPair struct {
	TokenType    string `json:"token_type"`
	AccessToken  string `json:"access_token"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
}

func (s *AuthService) Login(
	ctx context.Context,
	email string,
	password string,
	ipAddress string,
	userAgent *string,
) (*TokenPair, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			_ = auth.CheckPassword(password, dummyPasswordHash)
			return nil, model.ErrInvalidCredentials
		}
		return nil, fmt.Errorf("finding user: %w", err)
	}

	if !auth.CheckPassword(password, user.PasswordHash) {
		return nil, model.ErrInvalidCredentials
	}

	switch user.Status {
	case model.StatusSuspended:
		return nil, model.ErrAccountSuspended
	case model.StatusPendingVerification:
		return nil, model.ErrAccountPending
	case model.StatusActive:
		// Proceed!
	default:
		return nil, model.ErrInvalidCredentials
	}

	rawRefreshToken, err := auth.GenerateOpaqueRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("generating refresh token: %w", err)
	}
	tokenHash := auth.HashRefreshToken(rawRefreshToken)
	now := time.Now().UTC()
	sess := &model.Session{
		UserID:    user.ID,
		TokenHash: tokenHash,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		ExpiresAt: now.Add(s.refreshTTL),
		FamilyID:  uuid.New(),
	}
	if err := s.sessionRepo.CreateWithLimit(ctx, sess, s.maxActiveSessions); err != nil {
		return nil, fmt.Errorf("creating session: %w", err)
	}

	accessToken, err := auth.GenerateAccessToken(
		user.ID,
		sess.ID,
		user.CampusID,
		string(user.Role),
		user.WorkerRoleOrZero(),
		sess.FamilyID,
		s.accessTTL,
		s.privateKey,
	)
	if err != nil {
		return nil, fmt.Errorf("generating access token: %w", err)
	}

	return &TokenPair{
		TokenType:    "Bearer",
		AccessToken:  accessToken,
		ExpiresIn:    int(s.accessTTL.Seconds()),
		RefreshToken: rawRefreshToken,
	}, nil
}

func splitFullName(fullName string) (string, string) {
	parts := strings.Fields(strings.TrimSpace(fullName))
	if len(parts) == 0 {
		return "", ""
	}
	firstName := parts[0]
	lastName := strings.Join(parts[1:], " ")
	if lastName == "" {
		lastName = firstName
	}
	return firstName, lastName
}

func (s *AuthService) Register(ctx context.Context, input model.RegisterInput) (*model.UserMe, error) {
	role := model.Role(strings.ToLower(strings.TrimSpace(input.UserType)))
	if !model.IsSelfRegisterRole(role) {
		return nil, model.ErrInvalidRole
	}

	var email *string
	if input.Email != nil {
		if e := strings.ToLower(strings.TrimSpace(*input.Email)); e != "" {
			email = &e
		}
	}
	if email == nil || *email == "" {
		return nil, model.ErrEmailRequired
	}

	var phone *string
	if input.Phone != nil {
		if p := strings.TrimSpace(*input.Phone); p != "" {
			phone = &p
		}
	}

	if input.Password == nil {
		return nil, errors.New("password is required")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(*input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	firstName, lastName := splitFullName(input.FullName)
	affiliation := input.Affiliation
	if affiliation == "" {
		affiliation = model.AffiliationUM6P
	} else if !affiliation.Valid() {
		return nil, model.ErrInvalidInput
	}

	newUser := model.User{
		FirstName:    firstName,
		LastName:     lastName,
		Email:        email,
		PhoneNumber:  phone,
		Gender:       input.Gender,
		PasswordHash: string(hash),
		Affiliation:  affiliation,
		Role:         role,
		Status:       model.StatusPendingVerification,
		CampusID:     input.CampusID,
	}

	rawToken, err := auth.GenerateOpaqueRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("generating verification token: %w", err)
	}
	tokenHash := auth.HashRefreshToken(rawToken)
	expiresAt := time.Now().UTC().Add(s.emailVerificationTTL)

	eventPayload, err := json.Marshal(map[string]any{
		"fullName": input.FullName,
		"email":    email,
		"phone":    phone,
		"userType": string(role),
	})
	if err != nil {
		return nil, err
	}
	verificationPayload, err := json.Marshal(map[string]any{
		"userEmail": *email,
		"expiresAt": expiresAt.UTC().Format(time.RFC3339),
		"purpose":   "student_registration",
	})
	if err != nil {
		return nil, err
	}

	existing, err := s.evRepo.FindPendingStudentByEmail(ctx, *email)
	if err != nil && !errors.Is(err, model.ErrUserNotFound) {
		return nil, err
	}

	var userID int64
	if err == nil {
		if existing.Deleted || existing.Role != model.RoleStudent || existing.Status != model.StatusPendingVerification {
			return nil, model.ErrUserAlreadyExists
		}
		if err := s.evRepo.ReplacePendingStudentRegistration(ctx, existing.UserID, newUser, tokenHash, expiresAt, s.emailVerificationCooldown, s.emailVerificationDailyCap, verificationPayload); err != nil {
			return nil, err
		}
		userID = existing.UserID
	} else {
		exists, err := s.userRepo.CheckEmailOrPhoneExists(ctx, email, phone)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, model.ErrUserAlreadyExists
		}
		userID, err = s.evRepo.CreatePendingStudentWithVerification(ctx, newUser, tokenHash, expiresAt, eventPayload, verificationPayload)
		if err != nil {
			return nil, err
		}
	}

	s.dispatchVerificationEmail(*email, input.FullName, rawToken)
	return s.userRepo.FindMeByID(ctx, userID)
}

func (s *AuthService) Refresh(
	ctx context.Context,
	rawRefreshToken string,
	ipAddress string,
	userAgent *string,
) (*TokenPair, error) {
	TokenHash := auth.HashRefreshToken(rawRefreshToken)
	session, err := s.sessionRepo.FindByTokenHash(ctx, TokenHash)
	if err != nil {
		if errors.Is(err, model.ErrSessionNotFound) {
			return nil, model.ErrInvalidRefresh
		}
		return nil, fmt.Errorf("finding session by token hash: %w", err)
	}
	if session.RevokedAt != nil && session.RotatedAt != nil {
		if err := s.sessionRepo.RevokeFamily(ctx, session.FamilyID); err != nil {
			return nil, fmt.Errorf("revoking reused session family: %w", err)
		}
		return nil, model.ErrInvalidRefresh
	}
	if session.RevokedAt != nil || time.Now().UTC().After(session.ExpiresAt) {
		return nil, model.ErrInvalidRefresh
	}
	user, err := s.userRepo.FindByID(ctx, session.UserID)
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			return nil, model.ErrInvalidRefresh
		}
		return nil, fmt.Errorf("finding user for session: %w", err)
	}
	switch user.Status {
	case model.StatusActive:
	case model.StatusSuspended:
		return nil, model.ErrAccountSuspended
	default:
		return nil, model.ErrInvalidRefresh
	}
	newRawRefreshToken, err := auth.GenerateOpaqueRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("generating new refresh token: %w", err)
	}
	newNodeHash := auth.HashRefreshToken(newRawRefreshToken)
	now := time.Now().UTC()
	newSession := &model.Session{
		UserID:    user.ID,
		TokenHash: newNodeHash,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		ExpiresAt: now.Add(s.refreshTTL),
		FamilyID:  session.FamilyID,
	}
	if err := s.sessionRepo.Rotate(ctx, session.ID, newSession); err != nil {
		if errors.Is(err, model.ErrSessionNotFound) {
			return nil, model.ErrInvalidRefresh
		}
		return nil, fmt.Errorf("rotating session in repo: %w", err)
	}
	accessToken, err := auth.GenerateAccessToken(
		user.ID,
		newSession.ID,
		user.CampusID,
		string(user.Role),
		user.WorkerRoleOrZero(),
		newSession.FamilyID,
		s.accessTTL,
		s.privateKey,
	)
	if err != nil {
		return nil, fmt.Errorf("generating access token: %w", err)
	}
	return &TokenPair{
		TokenType:    "Bearer",
		AccessToken:  accessToken,
		ExpiresIn:    int(s.accessTTL.Seconds()),
		RefreshToken: newRawRefreshToken,
	}, nil
}

func (s *AuthService) Logout(ctx context.Context, rawRefreshToken string) error {
	tokenHash := auth.HashRefreshToken(rawRefreshToken)
	session, err := s.sessionRepo.FindByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, model.ErrSessionNotFound) {
			return nil
		}
		return fmt.Errorf("finding session for logout: %w", err)
	}
	if err := s.sessionRepo.RevokeByID(ctx, session.ID); err != nil {
		return fmt.Errorf("revoking session: %w", err)
	}
	return nil
}

func (s *AuthService) LogoutAll(ctx context.Context, userID int64) error {
	if err := s.sessionRepo.RevokeAllByUserID(ctx, userID); err != nil {
		return fmt.Errorf("revoking all sessions for user: %w", err)
	}
	return nil
}

func (s *AuthService) ListSessions(ctx context.Context, userID int64) ([]model.SessionSummary, error) {
	sessions, err := s.sessionRepo.ListActiveByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listing sessions for user: %w", err)
	}
	return sessions, nil
}

func (s *AuthService) RevokeSession(ctx context.Context, userID, sessionID int64) (bool, error) {
	revoked, err := s.sessionRepo.RevokeByIDForUser(ctx, userID, sessionID)
	if err != nil {
		return false, fmt.Errorf("revoking session for user: %w", err)
	}
	return revoked, nil
}

func (s *AuthService) GetMe(ctx context.Context, userID int64) (*model.UserMe, error) {
	user, err := s.userRepo.FindMeByID(ctx, userID)
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			return nil, model.ErrUserNotFound
		}
		return nil, fmt.Errorf("finding user profile by id %w", err)
	}
	return user, nil
}

func (s *AuthService) ResolveCampusID(ctx context.Context, code string) (int64, error) {
	campusCode := model.CampusCode(strings.ToLower(strings.TrimSpace(code)))
	if !campusCode.Valid() {
		return 0, fmt.Errorf("invalid campus code: %q", code)
	}
	return s.userRepo.FindCampusIDByCode(ctx, campusCode)
}

func (s *AuthService) UpdateMe(ctx context.Context, userID int64, input model.UpdateMeInput) (*model.UserMe, error) {
	if input.FullName != nil {
		firstName, lastName := splitFullName(*input.FullName)
		input.FirstName = &firstName
		input.LastName = &lastName
	}
	return s.userRepo.UpdateMe(ctx, userID, input)
}

func (s *AuthService) dispatchVerificationEmail(email, fullName, rawToken string) {
	verifyURL := s.appVerifyEmailURL + "#token=" + url.QueryEscape(rawToken)
	s.emailDispatcher.SendAsync(mailer.VerificationEmail{
		To:        email,
		Name:      fullName,
		VerifyURL: verifyURL,
		ExpiresIn: s.emailVerificationTTL,
	})
}

func (s *AuthService) VerifyEmail(ctx context.Context, rawToken string, password string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" || password == "" {
		return model.ErrInvalidVerificationToken
	}

	state, err := s.emailRepo.GetVerificationStateByTokenHash(ctx, auth.HashRefreshToken(rawToken))
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	if state.ConsumedAt != nil || !state.ExpiresAt.After(now) ||
		state.UserDeleted || state.UserRole != model.RoleStudent || state.UserStatus != model.StatusPendingVerification {
		return model.ErrInvalidVerificationToken
	}

	if !auth.CheckPassword(password, state.PasswordHash) {
		return model.ErrInvalidVerificationPassword
	}

	return s.evRepo.ConsumeVerificationTokenAndActivateStudent(ctx, state.TokenID, state.UserID, now)
}

func (s *AuthService) ResendVerification(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil
	}
	rawToken, err := auth.GenerateOpaqueRefreshToken()
	if err != nil {
		return fmt.Errorf("generating verification token: %w", err)
	}
	tokenHash := auth.HashRefreshToken(rawToken)
	expiresAt := time.Now().UTC().Add(s.emailVerificationTTL)
	payload, err := json.Marshal(map[string]any{
		"userEmail": email,
		"expiresAt": expiresAt.UTC().Format(time.RFC3339),
		"purpose":   "student_registration_resend",
	})
	if err != nil {
		return err
	}
	sent, err := s.evRepo.RotateResendVerificationToken(ctx, email, tokenHash, expiresAt, s.emailVerificationCooldown, s.emailVerificationDailyCap, payload)
	if err != nil {
		return err
	}
	if !sent {
		return nil
	}
	s.dispatchVerificationEmail(email, "there", rawToken)
	return nil
}

func (s *AuthService) CleanupExpiredPendingVerifications(ctx context.Context) (int, error) {
	return s.evRepo.DeleteExpiredPendingStudentsWithTokens(ctx, time.Now().UTC())
}
