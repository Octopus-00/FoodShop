package orders

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestLoadCompanyShopDayMapsRangesAndClosedDay(t *testing.T) {
	instant := time.Date(2026, 9, 7, 10, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name string
		rows pgx.Rows
		want int
	}{
		{"ranges", newOrderRows(
			[]any{"Europe/Zurich", pgtype.Text{String: "00:00:00", Valid: true}, pgtype.Text{String: "11:30:00", Valid: true}},
			[]any{"Europe/Zurich", pgtype.Text{String: "12:30:00", Valid: true}, pgtype.Text{String: "24:00:00", Valid: true}},
		), 2},
		{"closed", newOrderRows([]any{"Europe/Zurich", pgtype.Text{}, pgtype.Text{}}), 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := &orderReaderDBDouble{rows: []pgx.Rows{test.rows}}
			day, err := (&TransactionStore{db: db}).LoadCompanyShopDay(context.Background(), instant)
			if err != nil || day.Timezone != "Europe/Zurich" || len(day.Ranges) != test.want {
				t.Fatalf("day=%+v err=%v", day, err)
			}
			if len(db.queryArgs) != 1 || len(db.queryArgs[0]) != 1 || db.queryArgs[0][0] != instant {
				t.Fatalf("instant SQL=%v", db.queryArgs)
			}
		})
	}
}

func TestLoadCompanyShopDayRejectsMissingOrMalformedConfiguration(t *testing.T) {
	for _, test := range []struct {
		name string
		rows pgx.Rows
		want error
	}{
		{"missing", newOrderRows(), ErrDeliveryConfigurationMissing},
		{"half_range", newOrderRows([]any{"Europe/Zurich", pgtype.Text{String: "08:00:00", Valid: true}, pgtype.Text{}}), ErrInvalidDeliveryConfiguration},
		{"mixed_timezone", newOrderRows(
			[]any{"Europe/Zurich", pgtype.Text{String: "08:00:00", Valid: true}, pgtype.Text{String: "10:00:00", Valid: true}},
			[]any{"UTC", pgtype.Text{String: "12:00:00", Valid: true}, pgtype.Text{String: "14:00:00", Valid: true}},
		), ErrInvalidDeliveryConfiguration},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := (&TransactionStore{db: &orderReaderDBDouble{rows: []pgx.Rows{test.rows}}}).LoadCompanyShopDay(context.Background(), time.Now())
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v attendue=%v", err, test.want)
			}
		})
	}
}
