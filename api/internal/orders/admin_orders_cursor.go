package orders

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"time"
)

const adminOrderCursorMaxLength = 512

type adminOrderCursorPayload struct {
	Version     int                       `json:"v"`
	CreatedAt   string                    `json:"created_at"`
	ID          string                    `json:"id"`
	Direction   AdminOrderCursorDirection `json:"direction"`
	Fingerprint string                    `json:"filters"`
}

// Le curseur est opaque et non signé : il ne porte aucun droit. Toutes ses
// valeurs sont revalidées et les filtres sont liés à la requête courante.
func encodeAdminOrderCursor(position AdminOrderCursorPosition, direction AdminOrderCursorDirection, filter AdminOrderCursorFilter) (string, error) {
	if position.ID <= 0 || position.CreatedAt.IsZero() ||
		(direction != AdminOrderCursorNext && direction != AdminOrderCursorPrevious) {
		return "", ErrInvalidAdminOrderFilter
	}
	payload := adminOrderCursorPayload{
		Version: 1, CreatedAt: position.CreatedAt.UTC().Format(time.RFC3339Nano),
		ID: strconv.FormatInt(position.ID, 10), Direction: direction,
		Fingerprint: adminOrderFilterFingerprint(filter),
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

// Le décodage exige une base64, un JSON, un timestamp et un ID canoniques. Le
// fingerprint rattache aussi l'ancre aux filtres courants : le curseur demeure
// opaque pour le client et ne constitue jamais une autorisation.
func decodeAdminOrderCursor(value string, filter AdminOrderCursorFilter) (AdminOrderCursorPosition, AdminOrderCursorDirection, error) {
	if value == "" || len(value) > adminOrderCursorMaxLength {
		return AdminOrderCursorPosition{}, "", ErrInvalidAdminOrderFilter
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil || base64.RawURLEncoding.EncodeToString(data) != value {
		return AdminOrderCursorPosition{}, "", ErrInvalidAdminOrderFilter
	}
	var payload adminOrderCursorPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return AdminOrderCursorPosition{}, "", ErrInvalidAdminOrderFilter
	}
	canonical, err := json.Marshal(payload)
	if err != nil || !bytes.Equal(data, canonical) || payload.Version != 1 ||
		(payload.Direction != AdminOrderCursorNext && payload.Direction != AdminOrderCursorPrevious) ||
		payload.Fingerprint != adminOrderFilterFingerprint(filter) {
		return AdminOrderCursorPosition{}, "", ErrInvalidAdminOrderFilter
	}
	createdAt, err := time.Parse(time.RFC3339Nano, payload.CreatedAt)
	if err != nil || createdAt.IsZero() || createdAt.Location() != time.UTC ||
		createdAt.Format(time.RFC3339Nano) != payload.CreatedAt || createdAt.Nanosecond()%1000 != 0 {
		return AdminOrderCursorPosition{}, "", ErrInvalidAdminOrderFilter
	}
	id, err := strconv.ParseInt(payload.ID, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != payload.ID {
		return AdminOrderCursorPosition{}, "", ErrInvalidAdminOrderFilter
	}
	return AdminOrderCursorPosition{CreatedAt: createdAt, ID: id}, payload.Direction, nil
}

func adminOrderFilterFingerprint(filter AdminOrderCursorFilter) string {
	statusText := ""
	if filter.Status != nil {
		statusText = string(*filter.Status)
	}
	customerType := ""
	if filter.CustomerType != nil {
		customerType = string(*filter.CustomerType)
	}
	// Fixed positions make absent filters explicit. B1 cursors have a different
	// fingerprint and receive the same neutral 400 as any mismatched cursor.
	filters, _ := json.Marshal([5]string{statusText, filter.Query, customerType, filter.CreatedFrom, filter.CreatedTo})
	hash := sha256.Sum256(filters)
	return hex.EncodeToString(hash[:])
}
