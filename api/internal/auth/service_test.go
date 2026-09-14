package auth

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"foodshop/api/internal/users"
)

// Une fonction munie de FindByEmail sert de double : aucune base nécessaire.
type finderFunc func(context.Context, string) (users.User, error)

func (f finderFunc) FindByEmail(ctx context.Context, email string) (users.User, error) {
	return f(ctx, email)
}

// Cette assertion compile uniquement si le repository satisfait UserFinder.
var _ UserFinder = (*users.Repository)(nil)

// Table-driven : chaque scénario possède ses résultats de dépendances.
// Les assertions contrôlent le résultat ET les appels, sans mesurer de durée.
func TestAuthenticate(t *testing.T) {
	const email = "Mixed@Example.invalid"
	const canonicalEmail = "mixed@example.invalid"
	const password = "  fictitious password  "
	const hash = "fictitious stored hash"
	sensitive := errors.New(email + password + hash)
	for _, tc := range []struct {
		name                        string
		active, matches             bool
		repoErr, verifyErr, wantErr error
	}{
		{"A_success", true, true, nil, nil, nil},
		{"B_wrong_password", true, false, nil, nil, ErrInvalidCredentials},
		{"C_K_missing", false, false, users.ErrUserNotFound, nil, ErrInvalidCredentials},
		{"C_missing_matching_dummy", false, true, fmt.Errorf("wrapped: %w", users.ErrUserNotFound), nil, ErrInvalidCredentials},
		{"D_inactive_correct", false, true, nil, nil, ErrInvalidCredentials},
		{"E_inactive_incorrect", false, false, nil, nil, ErrInvalidCredentials},
		{"F_repository_error", true, false, sensitive, nil, sensitive},
		{"G_invalid_hash", true, false, nil, ErrInvalidHashFormat, ErrInvalidHashFormat},
		{"M_inactive_invalid_hash", false, false, nil, sensitive, sensitive},
		{"missing_verifier_error", false, false, users.ErrUserNotFound, sensitive, sensitive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			user := users.User{ID: 7, Email: canonicalEmail, PasswordHash: hash, FirstName: "First",
				LastName: "Last", Role: "ADMIN", CustomerType: "INDIVIDUAL", Active: tc.active}
			repoCalls, verifyCalls := 0, 0
			finder := finderFunc(func(gotCtx context.Context, gotEmail string) (users.User, error) {
				repoCalls++
				if gotCtx != ctx || gotEmail != canonicalEmail {
					t.Fatal("I/J: contexte ou email canonique incorrect")
				}
				return user, tc.repoErr
			})
			var receivedHash string
			verifier := PasswordVerifier(func(gotPassword, gotHash string) (bool, error) {
				verifyCalls++
				if gotPassword != password {
					t.Fatal("J: mot de passe transformé")
				}
				receivedHash = gotHash
				return tc.matches, tc.verifyErr
			})
			service, err := NewService(finder, verifier)
			if err != nil {
				t.Fatal("construction impossible")
			}
			got, err := service.Authenticate(ctx, email, password)
			if repoCalls != 1 {
				t.Fatal("un appel repository attendu")
			}
			if tc.wantErr == nil {
				want := AuthenticatedUser{ID: 7, Email: canonicalEmail, FirstName: "First", LastName: "Last", Role: "ADMIN", CustomerType: "INDIVIDUAL"}
				if err != nil || got != want {
					t.Fatal("A: résultat public incorrect")
				}
			} else {
				if got != (AuthenticatedUser{}) || !errors.Is(err, tc.wantErr) {
					t.Fatal("erreur ou résultat incorrect")
				}
				if tc.wantErr == ErrInvalidCredentials && err != ErrInvalidCredentials {
					t.Fatal("erreur publique différente")
				}
				if tc.wantErr != ErrInvalidCredentials && errors.Is(err, ErrInvalidCredentials) {
					t.Fatal("erreur technique masquée")
				}
				for _, secret := range []string{email, password, hash} {
					if strings.Contains(err.Error(), secret) {
						t.Fatal("donnée sensible dans le message")
					}
				}
			}
			missing := errors.Is(tc.repoErr, users.ErrUserNotFound)
			if tc.repoErr != nil && !missing {
				if verifyCalls != 0 {
					t.Fatal("vérification malgré erreur repository")
				}
			} else {
				if verifyCalls != 1 {
					t.Fatal("une vérification attendue, même si inactif ou absent")
				}
				if missing {
					if receivedHash != service.dummyHash || receivedHash == hash {
						t.Fatal("K: mauvaise empreinte factice")
					}
				} else if receivedHash != hash {
					t.Fatal("L: empreinte repository non transmise")
				}
			}
		})
	}
}

func TestServiceRealVerifier(t *testing.T) {
	// Vérification réelle du raccordement à password.go, sans aucun compte réel.
	encoded, err := HashPassword("fictitious correct password")
	if err != nil {
		t.Fatal("préparation impossible")
	}
	found := true
	finder := finderFunc(func(context.Context, string) (users.User, error) {
		if !found {
			return users.User{}, users.ErrUserNotFound
		}
		return users.User{ID: 1, Active: true, PasswordHash: encoded}, nil
	})
	service, err := NewService(finder, VerifyPassword)
	if err != nil {
		t.Fatal("construction impossible")
	}
	if _, _, err := parsePasswordHash(service.dummyHash); err != nil {
		t.Fatal("profil factice invalide")
	}
	got, err := service.Authenticate(context.Background(), "fiction@example.invalid", "fictitious correct password")
	if err != nil || got.ID != 1 {
		t.Fatal("authentification réelle impossible")
	}
	found = false
	initialHash := service.dummyHash
	for _, password := range []string{"incorrect", "FoodShop fictitious timing-only password"} {
		got, err := service.Authenticate(context.Background(), "fiction@example.invalid", password)
		if got != (AuthenticatedUser{}) || err != ErrInvalidCredentials {
			t.Fatal("un absent ne doit jamais réussir")
		}
		if service.dummyHash != initialHash {
			t.Fatal("empreinte factice recréée")
		}
	}
}

func TestAuthenticateRejectsAccountWithoutPasswordUsingDummyHash(t *testing.T) {
	finder := finderFunc(func(context.Context, string) (users.User, error) {
		return users.User{ID: 8, Email: "invited@example.invalid", Active: true, PasswordHash: ""}, nil
	})
	verifyCalls := 0
	service, err := NewService(finder, func(_ string, hash string) (bool, error) {
		verifyCalls++
		if hash == "" {
			t.Fatal("nullable database hash reached verifier")
		}
		return true, nil
	})
	if err != nil {
		t.Fatal("construct auth service")
	}
	got, err := service.Authenticate(context.Background(), "invited@example.invalid", "arbitrary password")
	if got != (AuthenticatedUser{}) || err != ErrInvalidCredentials || verifyCalls != 1 {
		t.Fatal("account without password was not rejected uniformly")
	}
}

func TestAuthenticatedUserFields(t *testing.T) {
	// H : liste blanche des champs, plus forte que la seule exclusion JSON du hash.
	typ := reflect.TypeOf(AuthenticatedUser{})
	names := []string{"ID", "Email", "FirstName", "LastName", "Role", "CustomerType"}
	if typ.NumField() != len(names) {
		t.Fatal("champ public inattendu")
	}
	for i, name := range names {
		if typ.Field(i).Name != name {
			t.Fatal("champ public inattendu")
		}
	}
}

func TestNewServiceMissingDependency(t *testing.T) {
	if _, err := NewService(nil, VerifyPassword); err == nil {
		t.Fatal("repository absent accepté")
	}
	finder := finderFunc(func(context.Context, string) (users.User, error) { return users.User{}, nil })
	if _, err := NewService(finder, nil); err == nil {
		t.Fatal("vérificateur absent accepté")
	}
}
