package users

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/auth/passwordpolicy"
	"foodshop/api/internal/mailer"
)

var (
	ErrInvalidAdminUser            = errors.New("invalid admin user")
	ErrAdminUserForbidden          = errors.New("admin user creation forbidden")
	ErrEmailAlreadyExists          = errors.New("user email already exists")
	ErrCustomerNumberAlreadyExists = errors.New("customer number already exists")
)

type AdminCreateActor struct {
	UserID int64
	Role   string
}

type AdminCreateInput struct {
	Role, CustomerType, Email, Password, FirstName, LastName      string
	CustomerNumber, Phone, Address, PostalCode, Locality, Country *string
}

type AdminCreateParams struct {
	Role, CustomerType, Email, PasswordHash, FirstName, LastName  string
	CustomerNumber, Phone, Address, PostalCode, Locality, Country *string
	InvitationTokenHash                                           []byte
	InvitationActorID                                             int64
}

type AdminCreatedUser struct {
	ID                                                            int64
	Role, CustomerType, Email, FirstName, LastName                string
	CustomerNumber, Phone, Address, PostalCode, Locality, Country *string
	Active                                                        bool
	CreatedAt, UpdatedAt                                          time.Time
	PasswordSetupStatus                                           string
	InvitationTokenID                                             int64
	InvitationExpiresAt                                           time.Time
	PasswordSet                                                   bool
	InvitationStatus                                              string
}

type AdminCreateRepository interface {
	CreateAdminUser(context.Context, AdminCreateParams) (AdminCreatedUser, error)
}

type PasswordHasher func(string) (string, error)

type AdminCreateService struct {
	repository     AdminCreateRepository
	hashPassword   PasswordHasher
	generateSecret func() (string, []byte, error)
	mailer         mailer.PasswordMailer
	publicURL      string
	revoke         func(context.Context, int64) error
}

func NewAdminCreateService(repository AdminCreateRepository, hashPassword PasswordHasher) *AdminCreateService {
	return &AdminCreateService{repository: repository, hashPassword: hashPassword}
}

func (s *AdminCreateService) WithInvitation(generate func() (string, []byte, error), sender mailer.PasswordMailer, publicURL string, revoke func(context.Context, int64) error) *AdminCreateService {
	s.generateSecret = generate
	s.mailer = sender
	s.publicURL = publicURL
	s.revoke = revoke
	return s
}

func (s *AdminCreateService) Create(ctx context.Context, actor AdminCreateActor, input AdminCreateInput) (AdminCreatedUser, error) {
	if actor.UserID <= 0 || actor.Role != RoleAdmin {
		return AdminCreatedUser{}, ErrAdminUserForbidden
	}
	params, password, err := validateAdminCreate(input)
	if err != nil {
		return AdminCreatedUser{}, err
	}
	if s.repository == nil {
		return AdminCreatedUser{}, fmt.Errorf("users: create dependencies unavailable")
	}
	// Cette surface crée des comptes autonomes Individual : USER, EMPLOYEE ou
	// ADMIN. Une Company et son Main Account COMPANY suivent le workflow Companies.
	raw := ""
	if s.generateSecret != nil {
		raw, params.InvitationTokenHash, err = s.generateSecret()
		params.InvitationActorID = actor.UserID
		if err != nil {
			return AdminCreatedUser{}, fmt.Errorf("users: generate invitation failed")
		}
	} else {
		if s.hashPassword == nil {
			return AdminCreatedUser{}, fmt.Errorf("users: create dependencies unavailable")
		}
		if passwordpolicy.Validate(password) != nil {
			return AdminCreatedUser{}, ErrInvalidAdminUser
		}
		params.PasswordHash, err = s.hashPassword(password)
		if err != nil {
			return AdminCreatedUser{}, fmt.Errorf("users: hash password failed")
		}
	}
	created, err := s.repository.CreateAdminUser(ctx, params)
	if err != nil {
		if errors.Is(err, ErrEmailAlreadyExists) || errors.Is(err, ErrCustomerNumberAlreadyExists) {
			return AdminCreatedUser{}, err
		}
		return AdminCreatedUser{}, fmt.Errorf("users: create failed: %w", err)
	}
	// User, token d'invitation et événements sont déjà commités ici. L'email est
	// envoyé ensuite, hors transaction ; un échec révoque le token et est reflété
	// dans le statut de réponse sans supprimer le User créé.
	if raw != "" {
		created.PasswordSetupStatus = "INVITATION_SENT"
		link, linkErr := mailer.BuildPasswordLink(s.publicURL, "/set-password", raw)
		if linkErr != nil || s.mailer.SendPasswordInvitation(ctx, mailer.PasswordLinkMail{RecipientEmail: created.Email, RecipientName: created.FirstName + " " + created.LastName, Link: link, ExpiresAt: created.InvitationExpiresAt}) != nil {
			if s.revoke != nil {
				_ = s.revoke(context.Background(), created.InvitationTokenID)
			}
			created.PasswordSetupStatus = "DELIVERY_FAILED"
		}
	}
	return created, nil
}

func validateAdminCreate(input AdminCreateInput) (AdminCreateParams, string, error) {
	// CustomerType reste INDIVIDUAL pour les trois rôles créés par cette API.
	// Role contrôle les capacités ; il ne transforme pas le compte en Company.
	if input.CustomerType != CustomerIndividual ||
		(input.Role != RoleUser && input.Role != RoleEmployee && input.Role != RoleAdmin) {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	email, err := CanonicalizeEmail(input.Email)
	if err != nil {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	firstName, ok := requiredAdminText(input.FirstName, 100)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	lastName, ok := requiredAdminText(input.LastName, 100)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	customerNumber, ok := optionalNonEmptyAdminText(input.CustomerNumber, 50)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	phone, ok := optionalEmptyAsNilAdminText(input.Phone, 50)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	address, ok := optionalNonEmptyAdminText(input.Address, 255)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	postalCode, ok := optionalNonEmptyAdminText(input.PostalCode, 20)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	locality, ok := optionalNonEmptyAdminText(input.Locality, 100)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	country, ok := optionalNonEmptyAdminText(input.Country, 100)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	if input.Role == RoleUser && (address == nil || postalCode == nil || locality == nil || country == nil) {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	return AdminCreateParams{
		Role: input.Role, CustomerType: input.CustomerType, Email: email,
		FirstName: firstName, LastName: lastName, CustomerNumber: customerNumber,
		Phone: phone, Address: address, PostalCode: postalCode, Locality: locality, Country: country,
	}, input.Password, nil
}

func requiredAdminText(value string, max int) (string, bool) {
	if !utf8.ValidString(value) {
		return "", false
	}
	value = strings.TrimSpace(value)
	return value, value != "" && utf8.RuneCountInString(value) <= max
}

func optionalNonEmptyAdminText(value *string, max int) (*string, bool) {
	if value == nil {
		return nil, true
	}
	trimmed, ok := requiredAdminText(*value, max)
	if !ok {
		return nil, false
	}
	return &trimmed, true
}

func optionalEmptyAsNilAdminText(value *string, max int) (*string, bool) {
	if value == nil {
		return nil, true
	}
	if !utf8.ValidString(*value) {
		return nil, false
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil, true
	}
	if utf8.RuneCountInString(trimmed) > max {
		return nil, false
	}
	return &trimmed, true
}
