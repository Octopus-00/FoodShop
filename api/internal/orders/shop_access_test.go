package orders

import (
	"context"
	"errors"
	"testing"
	"time"

	"foodshop/api/internal/sessions"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestCompanyShopAccessStatusUsesSharedSchedule(t *testing.T) {
	now := time.Date(2026, 9, 7, 8, 0, 0, 0, time.UTC) // 10:00 Europe/Zurich.
	db := &orderReaderDBDouble{
		row: customerRow{values: []any{int64(71)}},
		rows: []pgx.Rows{newOrderRows([]any{"Europe/Zurich",
			pgtype.Text{String: "10:00:00", Valid: true},
			pgtype.Text{String: "11:00:00", Valid: true}})},
	}
	status, err := NewCompanyShopAccessService(db, func() time.Time { return now }).Status(
		context.Background(), sessions.Identity{UserID: 42, Role: "USER", CustomerType: "COMPANY"}, nil,
	)
	if err != nil || !status.Open || status.Timezone != "Europe/Zurich" {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	if len(db.rowArgs) != 1 || len(db.rowArgs[0]) != 1 || db.rowArgs[0][0] != int64(42) {
		t.Fatalf("résolution compte principal=%v", db.rowArgs)
	}
}

func TestCompanyShopAccessContextAndAuthorization(t *testing.T) {
	service := NewCompanyShopAccessService(&orderReaderDBDouble{}, time.Now)
	individual := sessions.Identity{UserID: 1, Role: "USER", CustomerType: "INDIVIDUAL"}
	employee := sessions.Identity{UserID: 2, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}
	companyID := int64(9)
	if _, err := service.Status(context.Background(), individual, nil); !errors.Is(err, ErrCompanyContextNotAllowed) {
		t.Fatalf("Individual status err=%v", err)
	}
	if err := service.AuthorizeCatalog(context.Background(), individual, nil); err != nil {
		t.Fatalf("Catalogue Individual err=%v", err)
	}
	if err := service.AuthorizeCatalog(context.Background(), individual, &companyID); !errors.Is(err, ErrCompanyContextNotAllowed) {
		t.Fatalf("Contexte Individual err=%v", err)
	}
	if _, err := service.Status(context.Background(), employee, nil); !errors.Is(err, ErrCompanyContextNotAllowed) {
		t.Fatalf("Employee status err=%v", err)
	}
}

func TestCompanyShopAccessRejectsUnauthorizedEmployeeBeforeSchedule(t *testing.T) {
	db := &orderReaderDBDouble{row: customerRow{err: pgx.ErrNoRows}}
	companyID := int64(9)
	err := NewCompanyShopAccessService(db, time.Now).AuthorizeCatalog(context.Background(),
		sessions.Identity{UserID: 2, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &companyID)
	if !errors.Is(err, ErrCompanyShopAccessDenied) || len(db.queries) != 0 {
		t.Fatalf("err=%v scheduleQueries=%d", err, len(db.queries))
	}
}

func TestCompanyShopAccessAuthorizesEmployeeWithoutReadingSchedule(t *testing.T) {
	db := &orderReaderDBDouble{row: customerRow{values: []any{int64(9)}}}
	companyID := int64(9)
	err := NewCompanyShopAccessService(db, time.Now).AuthorizeCatalog(context.Background(),
		sessions.Identity{UserID: 2, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &companyID)
	if err != nil || len(db.queries) != 0 {
		t.Fatalf("err=%v scheduleQueries=%d", err, len(db.queries))
	}
}
