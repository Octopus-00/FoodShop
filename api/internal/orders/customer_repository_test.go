package orders

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type customerRow struct {
	values []any
	err    error
}

func (row customerRow) Scan(destinations ...any) error {
	if row.err != nil {
		return row.err
	}
	if len(destinations) != len(row.values) {
		return errors.New("unexpected scan destination count")
	}
	for index, destination := range destinations {
		target := reflect.ValueOf(destination).Elem()
		if row.values[index] == nil {
			target.Set(reflect.Zero(target.Type()))
			continue
		}
		target.Set(reflect.ValueOf(row.values[index]))
	}
	return nil
}

type customerDBDouble struct {
	rows    []pgx.Row
	queries []string
	args    [][]any
}

func (*customerDBDouble) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	panic("unexpected Exec")
}

func (*customerDBDouble) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("unexpected Query")
}

func (db *customerDBDouble) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	db.queries = append(db.queries, sql)
	db.args = append(db.args, append([]any(nil), args...))
	if len(db.rows) == 0 {
		return customerRow{err: errors.New("unexpected QueryRow")}
	}
	row := db.rows[0]
	db.rows = db.rows[1:]
	return row
}

func TestResolveIndividualMapsFactsAndPreservesNulls(t *testing.T) {
	db := &customerDBDouble{rows: []pgx.Row{userRow(11, "C-11", true)}}
	resolution, err := (&TransactionStore{db: db}).ResolveIndividual(context.Background(), 11)
	if err != nil {
		t.Fatal(err)
	}
	if resolution.User.ID != 11 || resolution.User.CustomerNumber == nil || *resolution.User.CustomerNumber != "C-11" {
		t.Fatalf("faits User incorrects: %+v", resolution.User)
	}
	if resolution.User.Phone != nil || resolution.User.Address != nil || resolution.User.PostalCode != nil || resolution.User.Locality != nil || resolution.User.Country != nil {
		t.Fatalf("NULL SQL non préservés: %+v", resolution.User)
	}
	assertQueriesUseForUpdate(t, db)
}

func TestResolveIndividualErrors(t *testing.T) {
	private := errors.New("private database detail")
	for _, test := range []struct {
		name string
		row  pgx.Row
		want error
	}{
		{name: "absent", row: customerRow{err: pgx.ErrNoRows}, want: ErrCustomerNotFound},
		{name: "database", row: customerRow{err: private}, want: private},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := &customerDBDouble{rows: []pgx.Row{test.row}}
			_, err := (&TransactionStore{db: db}).ResolveIndividual(context.Background(), 99)
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v, attendue=%v", err, test.want)
			}
			if test.name == "database" && strings.Contains(err.Error(), private.Error()) {
				t.Fatalf("détail SQL exposé: %v", err)
			}
		})
	}
}

func TestResolveMainAccountCompany(t *testing.T) {
	db := &customerDBDouble{rows: []pgx.Row{
		companyRow(21, 12, true),
		userRow(12, "COMP-12", true),
	}}
	resolution, err := (&TransactionStore{db: db}).ResolveMainAccountCompany(context.Background(), 12)
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Company.ID != 21 || resolution.Company.Name != "Entreprise test" || resolution.Company.Address != "Rue société 1" {
		t.Fatalf("snapshots Company incorrects: %+v", resolution.Company)
	}
	if resolution.MainAccount.ID != 12 || resolution.Company.MainAccountUserID != 12 {
		t.Fatalf("compte principal incorrect: %+v", resolution)
	}
	if len(db.args) != 2 || !reflect.DeepEqual(db.args[0], []any{int64(12)}) || !reflect.DeepEqual(db.args[1], []any{int64(12)}) {
		t.Fatalf("arguments inattendus: %#v", db.args)
	}
	assertQueriesUseForUpdate(t, db)
}

func TestResolveMainAccountCompanyAbsent(t *testing.T) {
	db := &customerDBDouble{rows: []pgx.Row{customerRow{err: pgx.ErrNoRows}}}
	_, err := (&TransactionStore{db: db}).ResolveMainAccountCompany(context.Background(), 12)
	if !errors.Is(err, ErrCompanyNotFound) {
		t.Fatalf("erreur=%v", err)
	}
}

func TestResolveMainAccountCompanyMissingReferencedUserIsTechnicalFailure(t *testing.T) {
	db := &customerDBDouble{rows: []pgx.Row{
		companyRow(21, 12, true),
		customerRow{err: pgx.ErrNoRows},
	}}
	_, err := (&TransactionStore{db: db}).ResolveMainAccountCompany(context.Background(), 12)
	if !errors.Is(err, errInconsistentCompanyMainAccount) || errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("incohérence mal encapsulée: %v", err)
	}
}

func TestResolveEmployeeCompany(t *testing.T) {
	// main account 12 est verrouillé avant employee 30 : ordre croissant stable.
	db := &customerDBDouble{rows: []pgx.Row{
		companyRow(21, 12, true),
		userRow(12, "COMP-12", true),
		userRowWithRole(30, nil, true, "INDIVIDUAL", "EMPLOYEE"),
		permissionRow(21, 30, false),
	}}
	resolution, err := (&TransactionStore{db: db}).ResolveEmployeeCompany(context.Background(), 30, 21)
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Employee.ID != 30 || resolution.MainAccount.ID != 12 || resolution.Company.ID != 21 {
		t.Fatalf("résolution incorrecte: %+v", resolution)
	}
	if resolution.Permission.Active {
		t.Fatal("permission inactive transformée en permission active")
	}
	if len(db.args) != 4 || !reflect.DeepEqual(db.args[1], []any{int64(12)}) || !reflect.DeepEqual(db.args[2], []any{int64(30)}) {
		t.Fatalf("ordre de verrouillage User incorrect: %#v", db.args)
	}
	if strings.Contains(db.queries[3], "active = TRUE") {
		t.Fatal("la requête masque les permissions inactives")
	}
	assertQueriesUseForUpdate(t, db)
}

func TestResolveEmployeeCompanyMissingFacts(t *testing.T) {
	tests := []struct {
		name string
		rows []pgx.Row
		want error
	}{
		{"company", []pgx.Row{customerRow{err: pgx.ErrNoRows}}, ErrCompanyNotFound},
		{"employee", []pgx.Row{companyRow(21, 40, true), customerRow{err: pgx.ErrNoRows}}, ErrCustomerNotFound},
		{"permission", []pgx.Row{companyRow(21, 12, true), userRow(12, "COMP-12", true), userRowWithRole(30, nil, true, "INDIVIDUAL", "EMPLOYEE"), customerRow{err: pgx.ErrNoRows}}, ErrEmployeePermissionNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := &customerDBDouble{rows: test.rows}
			_, err := (&TransactionStore{db: db}).ResolveEmployeeCompany(context.Background(), 30, 21)
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v, attendue=%v", err, test.want)
			}
		})
	}
}

func userRow(id int64, customerNumber string, active bool) pgx.Row {
	return userRowWithRole(id, &customerNumber, active, "COMPANY", "USER")
}

func userRowWithRole(id int64, customerNumber *string, active bool, customerType, role string) pgx.Row {
	return customerRow{values: []any{
		id, customerNumber, "Prénom", "Nom", "fixture@example.invalid", nil,
		nil, nil, nil, nil, customerType, role, active,
	}}
}

func companyRow(id, mainAccountID int64, active bool) pgx.Row {
	phone, email := "+41000000000", "company@example.invalid"
	return customerRow{values: []any{
		id, "Entreprise test", "Rue société 1", "1000", "Lausanne", "CH",
		&phone, &email, active, mainAccountID,
	}}
}

func permissionRow(companyID, employeeID int64, active bool) pgx.Row {
	return customerRow{values: []any{companyID, employeeID, active}}
}

func assertQueriesUseForUpdate(t *testing.T, db *customerDBDouble) {
	t.Helper()
	for _, query := range db.queries {
		if !strings.Contains(query, "FOR UPDATE") {
			t.Fatalf("requête sans verrou: %s", query)
		}
	}
}
