package orders

import (
	cryptorand "crypto/rand"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	orderNumberAlphabet         = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	orderNumberSuffixLength     = 6
	orderNumberRandomLimit      = byte(252) // plus grand multiple de 36 inférieur à 256
	orderNumberUniqueConstraint = "orders_order_number_key"
)

type OrderNumberGenerator struct {
	random   io.Reader
	location *time.Location
}

// NewOrderNumberGenerator utilise crypto/rand et le fuseau métier explicite.
func NewOrderNumberGenerator() (*OrderNumberGenerator, error) {
	location, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		return nil, orderNumberFailure{operation: "load timezone", cause: err}
	}
	return newOrderNumberGenerator(cryptorand.Reader, location), nil
}

func newOrderNumberGenerator(random io.Reader, location *time.Location) *OrderNumberGenerator {
	return &OrderNumberGenerator{random: random, location: location}
}

// Generate reçoit l'instant logique du futur Service. Le rejet des octets 252
// à 255 évite le biais qu'introduirait un modulo direct de 256 par 36.
func (generator *OrderNumberGenerator) Generate(instant time.Time) (string, error) {
	suffix := make([]byte, 0, orderNumberSuffixLength)
	buffer := []byte{0}
	for len(suffix) < orderNumberSuffixLength {
		if _, err := io.ReadFull(generator.random, buffer); err != nil {
			return "", orderNumberFailure{operation: "read random source", cause: err}
		}
		if buffer[0] >= orderNumberRandomLimit {
			continue
		}
		suffix = append(suffix, orderNumberAlphabet[int(buffer[0])%len(orderNumberAlphabet)])
	}
	return "FS-" + instant.In(generator.location).Format("20060102") + "-" + string(suffix), nil
}

// IsOrderNumberConflict reconnaît uniquement l'unicité du numéro de commande.
// Une autre violation 23505 conserve sa propre signification.
func IsOrderNumberConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) &&
		pgErr.Code == "23505" &&
		pgErr.ConstraintName == orderNumberUniqueConstraint
}

// mapOrderNumberConflict transforme uniquement la contrainte reconnue en
// erreur métier classifiable. Les autres causes restent inchangées afin que le
// futur Repository puisse appliquer leur mapping propre.
func mapOrderNumberConflict(cause error) error {
	if !IsOrderNumberConflict(cause) {
		return cause
	}
	return orderNumberConflict{cause: cause}
}

type orderNumberConflict struct{ cause error }

func (failure orderNumberConflict) Error() string { return ErrOrderNumberConflict.Error() }
func (failure orderNumberConflict) Unwrap() []error {
	return []error{ErrOrderNumberConflict, failure.cause}
}

type orderNumberFailure struct {
	operation string
	cause     error
}

func (failure orderNumberFailure) Error() string {
	return fmt.Sprintf("order number: %s failed", failure.operation)
}

func (failure orderNumberFailure) Unwrap() error { return failure.cause }
