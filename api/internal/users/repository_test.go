// Les tests exercent l'API publique sans PostgreSQL : aucun utilisateur n'est créé.
package users_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"foodshop/api/internal/users"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// queryDouble enregistre contexte, SQL et arguments pour contrôler leur transmission.
// Sa signature suffit à satisfaire QueryRower : aucune bibliothèque de mocks requise.
type queryDouble struct {
	ctx   context.Context
	sql   string
	args  []any
	row   pgx.Row
	calls int
}

func (d *queryDouble) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	d.ctx, d.sql, d.args = ctx, sql, args
	d.calls++
	return d.row
}

// pgx.Row ne demande que Scan. Cette fonction adaptable simule soit une ligne,
// soit une erreur du pilote, sans ouvrir de connexion réseau.
type rowDouble func(dest ...any) error

func (r rowDouble) Scan(dest ...any) error { return r(dest...) }

// Un test reçoit *testing.T pour signaler un échec. Les cas table-driven font
// varier les enums et active ; t.Run donne un nom distinct à chaque scénario.
func TestFindByEmailFound(t *testing.T) {
	for _, tc := range []struct {
		role         string
		customerType string
		active       bool
	}{
		{"USER", "INDIVIDUAL", true},
		{"EMPLOYEE", "INDIVIDUAL", false},
		{"ADMIN", "INDIVIDUAL", true},
	} {
		t.Run(tc.role, func(t *testing.T) {
			// A/G : valeurs différentes pour détecter une inversion de colonnes.
			want := users.User{ID: 42, Email: "test@example.invalid", PasswordHash: "fictive-hash",
				FirstName: "Prenom", LastName: "Nom", CustomerType: tc.customerType,
				Role: tc.role, Active: tc.active}
			inputEmail := "Test@Example.INVALID"
			db := &queryDouble{row: rowDouble(func(dest ...any) error {
				values := []any{want.ID, want.Email, want.PasswordHash, want.FirstName,
					want.LastName, want.CustomerType, want.Role, want.Active}
				if len(dest) != len(values) {
					t.Fatal("nombre de destinations Scan incorrect")
				}
				// Le double remplit les pointeurs comme Scan ; il ne simule pas les codecs pgx.
				for i, value := range values {
					pointer := reflect.ValueOf(dest[i])
					if pointer.Kind() != reflect.Pointer || pointer.Elem().Type() != reflect.TypeOf(value) {
						t.Fatalf("type de destination incorrect à la colonne %d", i)
					}
					pointer.Elem().Set(reflect.ValueOf(value))
				}
				return nil
			})}
			// E : un contexte annulable distinct permet de détecter son remplacement.
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			got, err := users.NewRepository(db).FindByEmail(ctx, inputEmail)
			if err != nil || got != want {
				t.Fatal("A/G : utilisateur incorrectement mappé")
			}
			if db.ctx != ctx {
				t.Fatal("E : contexte non transmis")
			}
			if db.calls != 1 {
				t.Fatal("un seul QueryRow attendu")
			}
			// D/F : vérifier les colonnes et $1, en ignorant uniquement les espaces SQL.
			wantSQL := "SELECT id, email, COALESCE(password_hash, ''), first_name, last_name, customer_type, role, active FROM users WHERE email = $1;"
			if strings.Join(strings.Fields(db.sql), " ") != wantSQL {
				t.Fatal("D/F : requête SQL inattendue")
			}
			if len(db.args) != 1 || db.args[0] != want.Email {
				t.Fatal("D : email canonique non transmis séparément")
			}
		})
	}
}

func TestFindByEmailErrors(t *testing.T) {
	// C : une cause PostgreSQL volontairement sensible ne doit pas apparaître
	// dans Error(), mais son type et son identité doivent rester accessibles.
	cause := &pgconn.PgError{Code: "08006", Message: "fictive-sensitive-value"}
	for _, tc := range []struct {
		name  string
		cause error
		want  error
	}{
		{"B_absent", pgx.ErrNoRows, users.ErrUserNotFound},
		{"B_absent_encapsule", fmt.Errorf("wrapped: %w", pgx.ErrNoRows), users.ErrUserNotFound},
		{"C_postgresql", cause, cause},
		{"C_contexte_annule", context.Canceled, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &queryDouble{row: rowDouble(func(dest ...any) error {
				// Une erreur de Scan peut survenir après avoir rempli un champ.
				*dest[0].(*int64) = 99
				return tc.cause
			})}
			got, err := users.NewRepository(db).FindByEmail(context.Background(), "test@example.invalid")
			if got != (users.User{}) || !errors.Is(err, tc.want) {
				t.Fatal("B/C : traduction d'erreur incorrecte")
			}
			if errors.Is(err, pgx.ErrNoRows) {
				t.Fatal("B : erreur pgx exposée pour un utilisateur absent")
			}
			if tc.cause == cause {
				var pgErr *pgconn.PgError
				if err == cause || !errors.As(err, &pgErr) || pgErr != cause {
					t.Fatal("C : cause non encapsulée")
				}
				if strings.Contains(err.Error(), cause.Message) {
					t.Fatal("C : message sensible exposé")
				}
			}
		})
	}
}

func TestFindByEmailRejectsInvalidParameterBeforeSQL(t *testing.T) {
	// Une entrée invalide n'atteint jamais PostgreSQL et son contenu ne peut donc
	// être concaténé ou copié dans une erreur du pilote.
	email := "  MiXeD@example.invalid' OR 1=1 --  "
	db := &queryDouble{row: rowDouble(func(...any) error { return pgx.ErrNoRows })}
	_, err := users.NewRepository(db).FindByEmail(context.Background(), email)
	if !errors.Is(err, users.ErrUserNotFound) {
		t.Fatal("erreur inattendue")
	}
	if db.calls != 0 {
		t.Fatal("D : email invalide transmis à PostgreSQL")
	}
}

func TestFindByEmailRejectsSQLLikeInvalidEmailsBeforeSQL(t *testing.T) {
	for _, email := range []string{`'`, `''`, `' OR 1=1 --`, `UNION SELECT`, `" ; --`, `'; SELECT 1; --`, "nul\x00@example.invalid"} {
		t.Run(fmt.Sprintf("%q", email), func(t *testing.T) {
			db := &queryDouble{row: rowDouble(func(...any) error { return pgx.ErrNoRows })}
			_, err := users.NewRepository(db).FindByEmail(context.Background(), email)
			if !errors.Is(err, users.ErrUserNotFound) || db.calls != 0 {
				t.Fatalf("invalid email reached SQL: calls=%d err=%v", db.calls, err)
			}
		})
	}
}

func TestFindByEmailSecondOrderApostropheRemainsData(t *testing.T) {
	const persisted = "o'connor@example.invalid"
	db := &queryDouble{row: rowDouble(func(dest ...any) error {
		values := []any{int64(7), persisted, "hash", "Robert'); SELECT 1;--", "東京", "INDIVIDUAL", "USER", true}
		for index, value := range values {
			reflect.ValueOf(dest[index]).Elem().Set(reflect.ValueOf(value))
		}
		return nil
	})}
	got, err := users.NewRepository(db).FindByEmail(context.Background(), persisted)
	if err != nil || got.Email != persisted || got.FirstName != "Robert'); SELECT 1;--" || got.LastName != "東京" {
		t.Fatalf("persisted data not returned verbatim: user=%+v err=%v", got, err)
	}
	if db.calls != 1 || len(db.args) != 1 || db.args[0] != persisted || strings.Contains(db.sql, persisted) {
		t.Fatalf("persisted value was not rebound safely: sql=%q args=%#v", db.sql, db.args)
	}
}

func TestUserJSONOmitsPasswordHash(t *testing.T) {
	// Protection complémentaire : le champ existe pour le service, pas pour le JSON.
	data, err := json.Marshal(users.User{PasswordHash: "fictive-sensitive-value"})
	if err != nil {
		t.Fatal("sérialisation impossible")
	}
	if strings.Contains(string(data), "PasswordHash") || strings.Contains(string(data), "fictive-sensitive-value") {
		t.Fatal("empreinte présente dans le JSON")
	}
}
