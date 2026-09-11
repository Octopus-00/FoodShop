package orders

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
)

var errInvalidCheckoutHTTPID = errors.New("invalid checkout HTTP identifier")

// Les DTO privés décrivent uniquement la représentation JSON de Checkout.
// L'Idempotency-Key reste un header HTTP et n'appartient donc pas au body.
type checkoutRequestDTO struct {
	CompanyID *string                  `json:"company_id"`
	Items     []checkoutItemRequestDTO `json:"items"`
}

type checkoutItemRequestDTO struct {
	ProductID string `json:"product_id"`
	Quantity  string `json:"quantity"`
}

// UnmarshalJSON complète DisallowUnknownFields : encoding/json compare sinon
// aussi les noms sans tenir compte de la casse, alors que le contrat est exact.
func (dto *checkoutRequestDTO) UnmarshalJSON(data []byte) error {
	type wire checkoutRequestDTO
	if err := rejectUnknownCheckoutFields(data, "company_id", "items"); err != nil {
		return err
	}
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*dto = checkoutRequestDTO(decoded)
	return nil
}

func (dto *checkoutItemRequestDTO) UnmarshalJSON(data []byte) error {
	type wire checkoutItemRequestDTO
	if err := rejectUnknownCheckoutFields(data, "product_id", "quantity"); err != nil {
		return err
	}
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*dto = checkoutItemRequestDTO(decoded)
	return nil
}

func rejectUnknownCheckoutFields(data []byte, allowed ...string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	known := make(map[string]struct{}, len(allowed))
	for _, field := range allowed {
		known[field] = struct{}{}
	}
	for field := range fields {
		if _, ok := known[field]; !ok {
			return fmt.Errorf("unknown checkout JSON field %q", field)
		}
	}
	return nil
}

// checkoutRequestFromDTO traduit la représentation HTTP vers la commande du
// domaine. Elle parse seulement les BIGINT : le Service conserve les contrôles
// métier portant sur la clé d'idempotence, les quantités et les ressources.
func checkoutRequestFromDTO(dto checkoutRequestDTO, idempotencyKey string) (CheckoutRequest, error) {
	var companyID *int64
	if dto.CompanyID != nil {
		parsed, err := parseCheckoutHTTPID(*dto.CompanyID)
		if err != nil {
			return CheckoutRequest{}, err
		}
		companyID = &parsed
	}

	items := make([]CheckoutItemRequest, len(dto.Items))
	for index, item := range dto.Items {
		productID, err := parseCheckoutHTTPID(item.ProductID)
		if err != nil {
			return CheckoutRequest{}, err
		}
		items[index] = CheckoutItemRequest{ProductID: productID, Quantity: item.Quantity}
	}

	return CheckoutRequest{IdempotencyKey: idempotencyKey, CompanyID: companyID, Items: items}, nil
}

// parseCheckoutHTTPID impose la forme canonique déjà employée par les routes
// FoodShop : entier positif, chiffres ASCII, sans signe ni zéro initial.
func parseCheckoutHTTPID(value string) (int64, error) {
	if value == "" || value[0] == '0' {
		return 0, errInvalidCheckoutHTTPID
	}
	for index := 0; index < len(value); index++ {
		if value[index] < '0' || value[index] > '9' {
			return 0, errInvalidCheckoutHTTPID
		}
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 {
		return 0, errInvalidCheckoutHTTPID
	}
	return parsed, nil
}

type checkoutResponseDTO struct {
	Order  checkoutOrderDTO       `json:"order"`
	Items  []checkoutOrderItemDTO `json:"items"`
	Events []checkoutEventDTO     `json:"events"`
}

type checkoutOrderDTO struct {
	ID                  string                     `json:"id"`
	OrderNumber         string                     `json:"order_number"`
	CustomerUserID      string                     `json:"customer_user_id"`
	CompanyID           *string                    `json:"company_id"`
	CreatedByUserID     string                     `json:"created_by_user_id"`
	Status              string                     `json:"status"`
	PaymentMode         string                     `json:"payment_mode"`
	PaymentStatus       string                     `json:"payment_status"`
	PlannedDeliveryDate string                     `json:"planned_delivery_date"`
	Customer            checkoutCustomerDTO        `json:"customer"`
	DeliveryAddress     checkoutDeliveryAddressDTO `json:"delivery_address"`
	Totals              checkoutTotalsDTO          `json:"totals"`
	CreatedAt           string                     `json:"created_at"`
	UpdatedAt           string                     `json:"updated_at"`
}

type checkoutCustomerDTO struct {
	Number *string `json:"number"`
	Name   *string `json:"name"`
	Email  *string `json:"email"`
	Phone  *string `json:"phone"`
}

type checkoutDeliveryAddressDTO struct {
	Address    string `json:"address"`
	PostalCode string `json:"postal_code"`
	Locality   string `json:"locality"`
	Country    string `json:"country"`
}

type checkoutTotalsDTO struct {
	TotalHTExactCents string `json:"total_ht_exact_cents"`
	TotalHTCents      string `json:"total_ht_cents"`
	TotalVATCents     string `json:"total_vat_cents"`
	CashRoundingCents string `json:"cash_rounding_cents"`
	TotalTTCCents     string `json:"total_ttc_cents"`
	TTCRoundingPolicy string `json:"total_ttc_rounding_policy"`
}

type checkoutOrderItemDTO struct {
	ID               string  `json:"id"`
	ProductID        *string `json:"product_id"`
	ProductReference string  `json:"product_reference"`
	ProductName      string  `json:"product_name"`
	ProductDetail    *string `json:"product_detail"`
	ProductOrigin    *string `json:"product_origin"`
	ProductUnit      string  `json:"product_unit"`
	Quantity         string  `json:"quantity"`
	UnitPriceCents   int32   `json:"unit_price_cents"`
	VATRate          string  `json:"vat_rate"`
	LineHTExactCents string  `json:"line_ht_exact_cents"`
	LineTotalCents   string  `json:"line_total_cents"`
	CreatedAt        string  `json:"created_at"`
}

type checkoutEventDTO struct {
	ID              string  `json:"id"`
	EventType       string  `json:"event_type"`
	CreatedByUserID *string `json:"created_by_user_id"`
	CreatedAt       string  `json:"created_at"`
}

// checkoutResponseFromOrderDetail construit une copie destinée à JSON. Les
// snapshots persistés dans Order et OrderItem restent la seule source exposée.
func checkoutResponseFromOrderDetail(detail OrderDetail) checkoutResponseDTO {
	order := detail.Order
	items := make([]checkoutOrderItemDTO, len(detail.Items))
	for index, item := range detail.Items {
		items[index] = checkoutOrderItemDTO{
			ID:               strconv.FormatInt(item.ID, 10),
			ProductID:        formatOptionalCheckoutID(item.ProductID),
			ProductReference: item.ProductReference,
			ProductName:      item.ProductName,
			ProductDetail:    copyCheckoutString(item.ProductDetail),
			ProductOrigin:    copyCheckoutString(item.ProductOrigin),
			ProductUnit:      item.ProductUnit,
			Quantity:         item.Quantity.PostgreSQLString(),
			UnitPriceCents:   int32(item.UnitPrice),
			VATRate:          item.VATRate.PostgreSQLString(),
			LineHTExactCents: item.LineHTExact.PostgreSQLString(),
			LineTotalCents:   item.LineTotal.PostgreSQLString(),
			CreatedAt:        formatCheckoutTimestamp(item.CreatedAt),
		}
	}

	events := make([]checkoutEventDTO, len(detail.Events))
	for index, event := range detail.Events {
		events[index] = checkoutEventDTO{
			ID:              strconv.FormatInt(event.ID, 10),
			EventType:       string(event.EventType),
			CreatedByUserID: formatOptionalCheckoutID(event.CreatedByUserID),
			CreatedAt:       formatCheckoutTimestamp(event.CreatedAt),
		}
	}

	return checkoutResponseDTO{
		Order: checkoutOrderDTO{
			ID:                  strconv.FormatInt(order.ID, 10),
			OrderNumber:         order.OrderNumber,
			CustomerUserID:      strconv.FormatInt(order.CustomerUserID, 10),
			CompanyID:           formatOptionalCheckoutID(order.CompanyID),
			CreatedByUserID:     strconv.FormatInt(order.CreatedByUserID, 10),
			Status:              string(order.Status),
			PaymentMode:         string(order.PaymentMode),
			PaymentStatus:       string(order.PaymentStatus),
			PlannedDeliveryDate: order.PlannedDeliveryDate.Format(time.DateOnly),
			Customer: checkoutCustomerDTO{
				Number: copyCheckoutString(order.CustomerNumber),
				Name:   copyCheckoutString(order.CustomerName),
				Email:  copyCheckoutString(order.CustomerEmail),
				Phone:  copyCheckoutString(order.CustomerPhone),
			},
			DeliveryAddress: checkoutDeliveryAddressDTO{
				Address:    order.DeliveryAddress,
				PostalCode: order.DeliveryPostalCode,
				Locality:   order.DeliveryLocality,
				Country:    order.DeliveryCountry,
			},
			Totals: checkoutTotalsDTO{
				TotalHTExactCents: order.TotalHTExact.PostgreSQLString(),
				TotalHTCents:      order.TotalHT.PostgreSQLString(),
				TotalVATCents:     order.TotalVAT.PostgreSQLString(),
				CashRoundingCents: order.CashRounding.PostgreSQLString(),
				TotalTTCCents:     order.TotalTTC.PostgreSQLString(),
				TTCRoundingPolicy: string(order.TTCRoundingPolicy),
			},
			CreatedAt: formatCheckoutTimestamp(order.CreatedAt),
			UpdatedAt: formatCheckoutTimestamp(order.UpdatedAt),
		},
		Items:  items,
		Events: events,
	}
}

func formatOptionalCheckoutID(value *int64) *string {
	if value == nil {
		return nil
	}
	formatted := strconv.FormatInt(*value, 10)
	return &formatted
}

func copyCheckoutString(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func formatCheckoutTimestamp(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}
