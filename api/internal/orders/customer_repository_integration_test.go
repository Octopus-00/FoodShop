package orders

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type customerIntegrationFixture struct {
	pool         *pgxpool.Pool
	individualID int64
	inactiveID   int64
	mainID       int64
	spareMainID  int64
	employeeID   int64
	companyID    int64
}

func TestCustomerResolutionPostgreSQL(t *testing.T) {
	fixture := newCustomerIntegrationFixture(t)
	ctx := context.Background()
	transactor := NewTransactor(fixture.pool)

	t.Run("individual valid and inactive", func(t *testing.T) {
		var valid, inactive IndividualResolution
		if err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			valid, err = store.ResolveIndividual(ctx, fixture.individualID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if valid.User.ID != fixture.individualID || !valid.User.Active || valid.User.Address == nil || *valid.User.Address != "Rue individuelle 1" {
			t.Fatalf("Individual valide incorrect: %+v", valid)
		}
		if err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			inactive, err = store.ResolveIndividual(ctx, fixture.inactiveID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if inactive.User.Active || inactive.User.ID != fixture.inactiveID {
			t.Fatalf("Individual inactif masqué: %+v", inactive)
		}
	})

	t.Run("main account company snapshots", func(t *testing.T) {
		var resolution MainAccountCompanyResolution
		if err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			resolution, err = store.ResolveMainAccountCompany(ctx, fixture.mainID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if resolution.MainAccount.ID != fixture.mainID || resolution.Company.ID != fixture.companyID ||
			resolution.Company.Name != "Entreprise résolution" || resolution.Company.Address != "Rue entreprise 2" {
			t.Fatalf("Company incorrecte: %+v", resolution)
		}
	})

	t.Run("employee permission active and inactive", func(t *testing.T) {
		resolve := func() EmployeeCompanyResolution {
			var resolution EmployeeCompanyResolution
			if err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
				var err error
				resolution, err = store.ResolveEmployeeCompany(ctx, fixture.employeeID, fixture.companyID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			return resolution
		}

		active := resolve()
		if active.Employee.ID != fixture.employeeID || active.MainAccount.ID != fixture.mainID || !active.Permission.Active {
			t.Fatalf("Employee actif incorrect: %+v", active)
		}
		if _, err := fixture.pool.Exec(ctx, `UPDATE company_employee_permissions SET active=FALSE WHERE company_id=$1 AND employee_user_id=$2`, fixture.companyID, fixture.employeeID); err != nil {
			t.Fatal(err)
		}
		inactive := resolve()
		if inactive.Permission.Active {
			t.Fatal("permission inactive rendue indistinguable")
		}
		if _, err := fixture.pool.Exec(ctx, `UPDATE company_employee_permissions SET active=TRUE WHERE company_id=$1 AND employee_user_id=$2`, fixture.companyID, fixture.employeeID); err != nil {
			t.Fatal(err)
		}
	})
}

func TestCustomerResolutionLocksPostgreSQLState(t *testing.T) {
	fixture := newCustomerIntegrationFixture(t)
	ctx := context.Background()

	t.Run("company deactivation", func(t *testing.T) {
		assertCustomerUpdateWaits(t, fixture.pool, func(store *TransactionStore) error {
			_, err := store.ResolveMainAccountCompany(ctx, fixture.mainID)
			return err
		}, `UPDATE companies SET active=FALSE WHERE id=$1`, fixture.companyID)
		mustCustomerExec(t, fixture.pool, `UPDATE companies SET active=TRUE WHERE id=$1`, fixture.companyID)
	})

	t.Run("main account deactivation", func(t *testing.T) {
		assertCustomerUpdateWaits(t, fixture.pool, func(store *TransactionStore) error {
			_, err := store.ResolveMainAccountCompany(ctx, fixture.mainID)
			return err
		}, `UPDATE users SET active=FALSE WHERE id=$1`, fixture.mainID)
		mustCustomerExec(t, fixture.pool, `UPDATE users SET active=TRUE WHERE id=$1`, fixture.mainID)
	})

	t.Run("employee permission deactivation", func(t *testing.T) {
		assertCustomerUpdateWaits(t, fixture.pool, func(store *TransactionStore) error {
			_, err := store.ResolveEmployeeCompany(ctx, fixture.employeeID, fixture.companyID)
			return err
		}, `UPDATE company_employee_permissions SET active=FALSE WHERE company_id=$1 AND employee_user_id=$2`, fixture.companyID, fixture.employeeID)
		mustCustomerExec(t, fixture.pool, `UPDATE company_employee_permissions SET active=TRUE WHERE company_id=$1 AND employee_user_id=$2`, fixture.companyID, fixture.employeeID)
	})

	// Le remplacement passe par le trigger 043. Il attend le verrou Company de
	// la résolution, puis termine sans deadlock après le commit Checkout.
	t.Run("main account trigger order", func(t *testing.T) {
		assertCustomerUpdateWaits(t, fixture.pool, func(store *TransactionStore) error {
			_, err := store.ResolveMainAccountCompany(ctx, fixture.mainID)
			return err
		}, `UPDATE companies SET main_account_user_id=$1 WHERE id=$2`, fixture.spareMainID, fixture.companyID)
		mustCustomerExec(t, fixture.pool, `UPDATE companies SET main_account_user_id=$1 WHERE id=$2`, fixture.mainID, fixture.companyID)
	})
}

func newCustomerIntegrationFixture(t *testing.T) customerIntegrationFixture {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Shared(t, "orders", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	t.Cleanup(pool.Close)
	stamp := time.Now().UnixNano()
	fixture := customerIntegrationFixture{pool: pool}

	insertUser := func(label, customerType, role string, active bool, address *string) int64 {
		var id int64
		err := pool.QueryRow(ctx, `INSERT INTO users
            (customer_number,email,password_hash,first_name,last_name,customer_type,role,address,postal_code,locality,country,active)
            VALUES ($1,$2,'fixture-not-a-password','Test','Resolution',$3,$4,$5,$6,$7,$8,$9)
            RETURNING id`,
			fmt.Sprintf("47D5-%d-%s", stamp, label),
			fmt.Sprintf("47d5-%d-%s@example.invalid", stamp, label),
			customerType, role, address,
			nullableFixtureValue(address, "1000"),
			nullableFixtureValue(address, "Lausanne"),
			nullableFixtureValue(address, "CH"), active,
		).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	individualAddress := "Rue individuelle 1"
	fixture.individualID = insertUser("individual", "INDIVIDUAL", "USER", true, &individualAddress)
	fixture.inactiveID = insertUser("inactive", "INDIVIDUAL", "USER", false, nil)
	fixture.mainID = insertUser("main", "COMPANY", "USER", true, nil)
	fixture.spareMainID = insertUser("spare", "COMPANY", "USER", true, nil)
	fixture.employeeID = insertUser("employee", "INDIVIDUAL", "EMPLOYEE", true, nil)

	if err := pool.QueryRow(ctx, `INSERT INTO companies
        (company_name,address,postal_code,locality,country,phone,email,active,main_account_user_id)
        VALUES ('Entreprise résolution','Rue entreprise 2','2000','Neuchâtel','CH','+41000000000',$1,TRUE,$2)
		RETURNING id`, fmt.Sprintf("company-%d@example.invalid", stamp), fixture.mainID).Scan(&fixture.companyID); err != nil {
		t.Fatal(err)
	}
	mustCustomerExec(t, pool, `INSERT INTO company_employee_permissions (company_id,employee_user_id,active) VALUES ($1,$2,TRUE)`, fixture.companyID, fixture.employeeID)

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM companies WHERE id=$1`, fixture.companyID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM users WHERE id=ANY($1)`, []int64{fixture.individualID, fixture.inactiveID, fixture.mainID, fixture.spareMainID, fixture.employeeID})
	})
	return fixture
}

func nullableFixtureValue(address *string, value string) *string {
	if address == nil {
		return nil
	}
	return &value
}

func assertCustomerUpdateWaits(
	t *testing.T,
	pool *pgxpool.Pool,
	resolve func(*TransactionStore) error,
	updateSQL string,
	args ...any,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	locked := make(chan struct{})
	release := make(chan struct{})
	resolutionDone := make(chan error, 1)
	go func() {
		resolutionDone <- NewTransactor(pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			if err := resolve(store); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	select {
	case <-locked:
	case err := <-resolutionDone:
		t.Fatalf("résolution terminée avant verrou: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	updateDone := make(chan error, 1)
	go func() {
		_, err := pool.Exec(ctx, updateSQL, args...)
		updateDone <- err
	}()
	select {
	case err := <-updateDone:
		close(release)
		t.Fatalf("UPDATE concurrent non bloqué: %v", err)
	case <-time.After(150 * time.Millisecond):
		// Le verrou est maintenu jusqu'à la fin logique de la transaction Checkout.
	}
	close(release)
	if err := <-resolutionDone; err != nil {
		t.Fatal(err)
	}
	if err := <-updateDone; err != nil {
		t.Fatal(err)
	}
}

type customerExecer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func mustCustomerExec(t *testing.T, db customerExecer, sql string, args ...any) {
	t.Helper()
	if _, err := db.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}
