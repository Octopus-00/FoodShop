package orders

import (
	"bytes"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestOrderNumberFormatAndZurichDate(t *testing.T) {
	location, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		t.Fatal(err)
	}
	// En septembre, 22:30 UTC appartient déjà au jour suivant à Zurich.
	instant := time.Date(2026, 9, 6, 22, 30, 0, 0, time.UTC)
	generator := newOrderNumberGenerator(bytes.NewReader([]byte{10, 7, 12, 4, 26, 2}), location)
	number, err := generator.Generate(instant)
	if err != nil {
		t.Fatal(err)
	}
	if number != "FS-20260907-KHME0C" {
		t.Fatalf("numéro=%q", number)
	}
	if !regexp.MustCompile(`^FS-[0-9]{8}-[A-Z0-9]{6}$`).MatchString(number) {
		t.Fatalf("format invalide: %q", number)
	}
}

func TestNewOrderNumberGeneratorLoadsFoodShopTimezone(t *testing.T) {
	generator, err := NewOrderNumberGenerator()
	if err != nil || generator.location.String() != "Europe/Zurich" {
		t.Fatalf("générateur par défaut: location=%v err=%v", generator, err)
	}
}

func TestOrderNumberRejectsBiasedBytesDeterministically(t *testing.T) {
	location := time.FixedZone("test", 0)
	// 252..255 sont rejetés, puis les six octets acceptés donnent ABCDEF.
	reader := bytes.NewReader([]byte{252, 253, 254, 255, 0, 1, 2, 3, 4, 5})
	number, err := newOrderNumberGenerator(reader, location).Generate(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	if err != nil || number != "FS-20260102-ABCDEF" {
		t.Fatalf("numéro=%q err=%v", number, err)
	}
}

func TestOrderNumberRandomFailureIsNeutralAndInspectable(t *testing.T) {
	private := errors.New("private random source detail")
	generator := newOrderNumberGenerator(errorReader{err: private}, time.UTC)
	_, err := generator.Generate(time.Time{})
	if !errors.Is(err, private) || err.Error() != "order number: read random source failed" {
		t.Fatalf("erreur random=%v", err)
	}
}

func TestIsOrderNumberConflict(t *testing.T) {
	orderNumber := &pgconn.PgError{Code: "23505", ConstraintName: "orders_order_number_key"}
	idempotency := &pgconn.PgError{Code: "23505", ConstraintName: "uq_orders_customer_idempotency_key"}
	wrongCode := &pgconn.PgError{Code: "23514", ConstraintName: "orders_order_number_key"}
	if !IsOrderNumberConflict(errors.Join(errors.New("insert failed"), orderNumber)) {
		t.Fatal("collision order_number non reconnue")
	}
	if IsOrderNumberConflict(idempotency) || IsOrderNumberConflict(wrongCode) || IsOrderNumberConflict(errors.New("other")) {
		t.Fatal("une autre erreur a été confondue avec order_number")
	}
	mapped := mapOrderNumberConflict(orderNumber)
	if !errors.Is(mapped, ErrOrderNumberConflict) || !errors.Is(mapped, orderNumber) {
		t.Fatalf("collision non mappée: %v", mapped)
	}
	if got := mapOrderNumberConflict(idempotency); got != idempotency || errors.Is(got, ErrOrderNumberConflict) {
		t.Fatalf("autre unicité remappée: %v", got)
	}
}

type errorReader struct{ err error }

func (reader errorReader) Read([]byte) (int, error) { return 0, reader.err }
