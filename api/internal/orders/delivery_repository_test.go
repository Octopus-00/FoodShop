package orders

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestLoadDeliveryConfigurationMapsSettingsDaysAndExceptions(t *testing.T) {
	settings := newOrderRows([]any{"Europe/Zurich", "10:00:00.123456"})
	days := newOrderRows([]any{int16(1), false}, []any{int16(2), true}, []any{int16(4), true})
	exceptions := newOrderRows([]any{"2026-09-08", true}, []any{"2026-09-09", false})
	db := &orderReaderDBDouble{rows: []pgx.Rows{settings, days, exceptions}}
	from := time.Date(2026, 9, 7, 23, 30, 0, 0, time.UTC)

	configuration, err := LoadDeliveryConfiguration(context.Background(), db, from)
	if err != nil {
		t.Fatal(err)
	}
	wantCutoff := int64((10*time.Hour + 123456*time.Microsecond) / time.Microsecond)
	if configuration.Timezone != "Europe/Zurich" || configuration.CompanyOrderCutoff.microsecondsSinceMidnight != wantCutoff ||
		!configuration.ActiveWeekdays[1] || !configuration.ActiveWeekdays[3] || len(configuration.DeliveryDateExceptions) != 2 ||
		configuration.DeliveryDateExceptions[0].Date.Format("2006-01-02") != "2026-09-08" ||
		!configuration.DeliveryDateExceptions[0].Available ||
		configuration.DeliveryDateExceptions[1].Date.Format("2006-01-02") != "2026-09-09" ||
		configuration.DeliveryDateExceptions[1].Available {
		t.Fatalf("configuration incorrecte: %+v", configuration)
	}
	if len(db.queries) != 3 || !reflect.DeepEqual(db.queryArgs[2], []any{"2026-09-08", "2036-09-15"}) {
		t.Fatalf("requêtes=%d arguments exceptions=%#v", len(db.queries), db.queryArgs)
	}
	if !settings.closed || !days.closed || !exceptions.closed {
		t.Fatal("les résultats SQL ne sont pas tous fermés")
	}
}

func TestLoadDeliveryConfigurationRejectsMissingOrMultipleSettings(t *testing.T) {
	for _, test := range []struct {
		name     string
		settings pgx.Rows
		want     error
	}{
		{"missing", newOrderRows(), ErrDeliveryConfigurationMissing},
		{"multiple", newOrderRows([]any{"Europe/Zurich", "10:00:00"}, []any{"Europe/Zurich", "11:00:00"}), ErrInvalidDeliveryConfiguration},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := &orderReaderDBDouble{rows: []pgx.Rows{test.settings}}
			_, err := LoadDeliveryConfiguration(context.Background(), db, time.Now())
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v attendue=%v", err, test.want)
			}
		})
	}
}

func TestLoadDeliveryConfigurationRejectsInvalidDatabaseValues(t *testing.T) {
	for _, test := range []struct {
		name     string
		settings [][]any
		days     [][]any
	}{
		{"timezone", [][]any{{"Invalid/Timezone", "10:00:00"}}, [][]any{{int16(2), true}}},
		{"cutoff", [][]any{{"Europe/Zurich", "25:00:00"}}, [][]any{{int16(2), true}}},
		{"weekday", [][]any{{"Europe/Zurich", "10:00:00"}}, [][]any{{int16(8), true}}},
		{"no_active_day", [][]any{{"Europe/Zurich", "10:00:00"}}, [][]any{{int16(2), false}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			rows := []pgx.Rows{newOrderRows(test.settings...)}
			if test.name != "timezone" && test.name != "cutoff" {
				rows = append(rows, newOrderRows(test.days...))
				if test.name == "no_active_day" {
					rows = append(rows, newOrderRows())
				}
			}
			db := &orderReaderDBDouble{rows: rows}
			_, err := LoadDeliveryConfiguration(context.Background(), db, time.Now())
			if !errors.Is(err, ErrInvalidDeliveryConfiguration) {
				t.Fatalf("erreur=%v", err)
			}
		})
	}
}

func TestLoadDeliveryConfigurationReturnsNeutralSQLFailure(t *testing.T) {
	private := errors.New("private delivery database detail")
	db := &orderReaderDBDouble{queryErr: private}
	_, err := LoadDeliveryConfiguration(context.Background(), db, time.Now())
	if !errors.Is(err, private) || strings.Contains(err.Error(), private.Error()) {
		t.Fatalf("erreur SQL incorrecte: %v", err)
	}
}

func TestTransactionStoreLoadDeliveryConfigurationDelegatesToSharedLoader(t *testing.T) {
	settings := newOrderRows([]any{"Europe/Zurich", "10:00:00"})
	days := newOrderRows([]any{int16(2), true})
	exceptions := newOrderRows()
	db := &orderReaderDBDouble{rows: []pgx.Rows{settings, days, exceptions}}
	from := time.Date(2026, 9, 7, 9, 0, 0, 0, time.UTC)

	configuration, err := (&TransactionStore{db: db}).LoadDeliveryConfiguration(context.Background(), from)
	if err != nil {
		t.Fatal(err)
	}
	if configuration.Timezone != "Europe/Zurich" || !configuration.ActiveWeekdays[1] || len(db.queries) != 3 {
		t.Fatalf("configuration déléguée incorrecte: configuration=%+v requêtes=%d", configuration, len(db.queries))
	}
}
