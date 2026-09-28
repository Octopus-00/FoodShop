package claims

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/orders"
)

type CreationStore interface {
	LockAdmin(context.Context, int64) error
	LockOrder(context.Context, int64) (LockedOrder, error)
	LockOrderItem(context.Context, int64, int64) (LockedOrderItem, error)
	CheckClaimCapacity(context.Context, int64, orders.Quantity, orders.Quantity) (bool, error)
	InsertClaim(context.Context, CreateClaimRecord) (Claim, error)
	InsertClaimEvent(context.Context, CreateClaimEventRecord) (ClaimEvent, error)
}

type ResolutionStore interface {
	LockClaim(context.Context, int64) (Claim, error)
	LockCreditOwner(context.Context, *int64, *int64) error
	LockReplacementProduct(context.Context, int64) error
	LockSourceInvoice(context.Context, int64) (int64, error)
	LoadAcceptedCreditQuantityRange(context.Context, int64, orders.Quantity) (CreditQuantityRange, error)
	ResolveClaim(context.Context, ResolveClaimRecord) (Claim, error)
	InsertClaimOutcome(context.Context, CreateClaimOutcomeRecord) (ClaimOutcome, error)
	InsertCreditNote(context.Context, CreateCreditNoteRecord) (CreditNote, error)
	InsertReplacement(context.Context, CreateReplacementRecord) (Replacement, error)
	InsertReplacementEvent(context.Context, CreateReplacementEventRecord) (ReplacementEvent, error)
	LoadClaimDetail(context.Context, int64) (ClaimDetail, error)
}

type PreparationStore interface {
	LockReplacement(context.Context, int64) (LockedReplacement, error)
	CurrentTime(context.Context) (time.Time, error)
	LoadDeliveryConfiguration(context.Context, time.Time) (orders.DeliveryConfiguration, error)
	ConsumeReplacementStock(context.Context, ConsumeReplacementStockRecord) error
	UpdateReplacementPrepared(context.Context, PrepareReplacementRecord) error
	UpdateReplacementDelivered(context.Context, DeliverReplacementRecord) error
}

type TransactionStore interface {
	CreationStore
	ResolutionStore
	PreparationStore
}

type Transactor interface {
	WithinTransaction(context.Context, func(TransactionStore) error) error
}

type Reader interface {
	ListClaims(context.Context, ClaimFilter) (ClaimPage, error)
	GetClaim(context.Context, int64) (ClaimDetail, error)
	ListClaimEvents(context.Context, int64) ([]ClaimEvent, error)
	GetClaimOutcome(context.Context, int64) (*ClaimOutcome, error)
	GetCreditNote(context.Context, int64) (*CreditNote, error)
	GetReplacement(context.Context, int64) (*Replacement, error)
	ListReplacementEvents(context.Context, int64) ([]ReplacementEvent, error)
}

type LockedOrder struct {
	Status             orders.OrderStatus
	OwnerUserID        *int64
	OwnerCompanyID     *int64
	DeliveryAddress    string
	DeliveryPostalCode string
	DeliveryLocality   string
	DeliveryCountry    string
}

type LockedOrderItem struct {
	Quantity         orders.Quantity
	ProductID        *int64
	ProductReference string
	ProductName      string
	ProductUnit      string
	UnitPrice        orders.UnitPriceCents
	VATRate          orders.VATRate
	PricingModel     orders.LinePricingModel
	PackageWeightKG  *string
}

type CreditQuantityRange struct {
	Before *orders.Quantity
	After  orders.Quantity
}

type LockedReplacement struct {
	ID                     int64
	ClaimID                int64
	ProductID              *int64
	ProductReference       string
	ProductName            string
	ProductUnit            string
	Quantity               orders.Quantity
	Status                 ReplacementStatus
	CompanyID              *int64
	PlannedDeliveryDate    *time.Time
	PreparedByAdminUserID  *int64
	PreparedAt             *time.Time
	DeliveredByAdminUserID *int64
	DeliveredAt            *time.Time
}

type CreateClaimRecord struct {
	OrderID              int64
	OrderItemID          int64
	Reason               ClaimReason
	Description          *string
	ClaimedQuantity      orders.Quantity
	CreatedByAdminUserID int64
}

type CreateClaimEventRecord struct {
	ClaimID              int64
	EventType            ClaimEventType
	CreatedByAdminUserID int64
	CreatedAt            time.Time
}

type ResolveClaimRecord struct {
	ClaimID               int64
	Status                ClaimStatus
	ResolvedByAdminUserID int64
	DecisionComment       *string
}

type CreateClaimOutcomeRecord struct {
	ClaimID              int64
	OutcomeType          ClaimOutcomeType
	CreatedByAdminUserID int64
	CreatedAt            time.Time
}

type CreateCreditNoteRecord struct {
	ClaimOutcomeID       int64
	SourceInvoiceID      int64
	OwnerUserID          *int64
	OwnerCompanyID       *int64
	InitialAmount        orders.Cents
	CreatedByAdminUserID int64
	CreatedAt            time.Time
}

type CreateReplacementRecord struct {
	ClaimOutcomeID       int64
	ProductID            int64
	ProductReference     string
	ProductName          string
	ProductUnit          string
	Quantity             orders.Quantity
	DeliveryAddress      string
	DeliveryPostalCode   string
	DeliveryLocality     string
	DeliveryCountry      string
	CreatedByAdminUserID int64
	CreatedAt            time.Time
}

type CreateReplacementEventRecord struct {
	ReplacementID int64
	EventType     ReplacementEventType
	AdminUserID   int64
	CreatedAt     time.Time
}

type ConsumeReplacementStockRecord struct {
	ReplacementID    int64
	ProductID        int64
	ProductReference string
	ProductName      string
	Quantity         orders.Quantity
	AdminUserID      int64
	CreatedAt        time.Time
}

type PrepareReplacementRecord struct {
	ReplacementID       int64
	PlannedDeliveryDate time.Time
	AdminUserID         int64
	PreparedAt          time.Time
}

type DeliverReplacementRecord struct {
	ReplacementID int64
	AdminUserID   int64
	DeliveredAt   time.Time
}

type Service struct {
	transactions Transactor
	reader       Reader
}

func NewService(transactions Transactor, reader Reader) *Service {
	return &Service{transactions: transactions, reader: reader}
}

func (service *Service) CreateClaim(ctx context.Context, command CreateClaimCommand) (Claim, error) {
	quantity, err := validateCreateClaimCommand(command)
	if err != nil {
		return Claim{}, err
	}

	var created Claim
	err = service.transactions.WithinTransaction(ctx, func(store TransactionStore) error {
		// La création est une opération Admin : elle part d'une Order DELIVERED et
		// de son OrderItem snapshoté. Le verrou de cette ligne sérialise ensuite le
		// calcul de capacité afin que deux Claims concurrentes ne sur-réclament pas.
		if err := store.LockAdmin(ctx, command.AdminUserID); err != nil {
			return err
		}
		order, err := store.LockOrder(ctx, command.OrderID)
		if err != nil {
			return err
		}
		if order.Status != orders.OrderStatusDelivered {
			return ErrOrderNotDelivered
		}
		item, err := store.LockOrderItem(ctx, command.OrderID, command.OrderItemID)
		if err != nil {
			return err
		}
		if err := orders.ValidateQuantityForPricingModel(quantity, item.ProductUnit, item.PricingModel); err != nil {
			return ErrInvalidQuantity
		}
		available, err := store.CheckClaimCapacity(ctx, command.OrderItemID, quantity, item.Quantity)
		if err != nil {
			return err
		}
		if !available {
			return ErrClaimQuantityExceeded
		}
		created, err = store.InsertClaim(ctx, CreateClaimRecord{
			OrderID: command.OrderID, OrderItemID: command.OrderItemID, Reason: command.Reason,
			Description: command.Description, ClaimedQuantity: quantity, CreatedByAdminUserID: command.AdminUserID,
		})
		if err != nil {
			return err
		}
		_, err = store.InsertClaimEvent(ctx, CreateClaimEventRecord{
			ClaimID: created.ID, EventType: ClaimEventCreated,
			CreatedByAdminUserID: command.AdminUserID, CreatedAt: created.CreatedAt,
		})
		return err
	})
	if err != nil {
		return Claim{}, err
	}
	return created, nil
}

func (service *Service) AcceptClaim(ctx context.Context, command AcceptClaimCommand) (ClaimDetail, error) {
	if err := validateAcceptClaimCommand(command); err != nil {
		return ClaimDetail{}, err
	}
	return service.resolveClaim(ctx, command.AdminUserID, command.ClaimID, ClaimStatusAccepted,
		command.DecisionComment, command.OutcomeType)
}

func (service *Service) RefuseClaim(ctx context.Context, command RefuseClaimCommand) (ClaimDetail, error) {
	if err := validateRefuseClaimCommand(command); err != nil {
		return ClaimDetail{}, err
	}
	return service.resolveClaim(ctx, command.AdminUserID, command.ClaimID, ClaimStatusRefused,
		command.DecisionComment, "")
}

func (service *Service) PrepareReplacement(
	ctx context.Context,
	command PrepareReplacementCommand,
) (ClaimDetail, error) {
	if command.AdminUserID <= 0 {
		return ClaimDetail{}, ErrAdminNotAllowed
	}
	if command.ReplacementID <= 0 {
		return ClaimDetail{}, ErrReplacementNotFound
	}

	var detail ClaimDetail
	err := service.transactions.WithinTransaction(ctx, func(store TransactionStore) error {
		if err := store.LockAdmin(ctx, command.AdminUserID); err != nil {
			return err
		}
		replacement, err := store.LockReplacement(ctx, command.ReplacementID)
		if err != nil {
			return err
		}
		if replacement.Status != ReplacementStatusPending {
			return ErrInvalidReplacementTransition
		}
		if replacement.ProductID == nil {
			return errors.New("claims service: active Replacement has no Product")
		}
		// La préparation est le seul moment où le Replacement consomme le Stock.
		// Débit, mouvement REPLACEMENT, passage à PREPARED et événement partagent
		// cette transaction : aucun de ces effets ne peut survivre isolément.
		logicalNow, err := store.CurrentTime(ctx)
		if err != nil {
			return err
		}
		plannedDeliveryDate, err := replacementDeliveryDate(ctx, store, replacement.CompanyID, logicalNow)
		if err != nil {
			return err
		}
		if err := store.ConsumeReplacementStock(ctx, ConsumeReplacementStockRecord{
			ReplacementID: replacement.ID, ProductID: *replacement.ProductID,
			ProductReference: replacement.ProductReference, ProductName: replacement.ProductName,
			Quantity: replacement.Quantity, AdminUserID: command.AdminUserID, CreatedAt: logicalNow,
		}); err != nil {
			return err
		}
		if err := store.UpdateReplacementPrepared(ctx, PrepareReplacementRecord{
			ReplacementID: replacement.ID, PlannedDeliveryDate: plannedDeliveryDate,
			AdminUserID: command.AdminUserID, PreparedAt: logicalNow,
		}); err != nil {
			return err
		}
		if _, err := store.InsertReplacementEvent(ctx, CreateReplacementEventRecord{
			ReplacementID: replacement.ID, EventType: ReplacementEventPrepared,
			AdminUserID: command.AdminUserID, CreatedAt: logicalNow,
		}); err != nil {
			return err
		}
		detail, err = store.LoadClaimDetail(ctx, replacement.ClaimID)
		if err != nil {
			return err
		}
		if err := validateClaimDetail(detail); err != nil {
			return err
		}
		if !validPreparedReplacementDetail(detail, replacement.ID, command.AdminUserID,
			plannedDeliveryDate, logicalNow) {
			return errors.New("claims service: prepared Replacement detail is inconsistent")
		}
		return nil
	})
	if err != nil {
		return ClaimDetail{}, err
	}
	return detail, nil
}

func replacementDeliveryDate(
	ctx context.Context,
	store PreparationStore,
	companyID *int64,
	logicalNow time.Time,
) (time.Time, error) {
	if companyID == nil {
		return orders.CalculateIndividualDeliveryDate(logicalNow)
	}
	configuration, err := store.LoadDeliveryConfiguration(ctx, logicalNow)
	if err != nil {
		return time.Time{}, err
	}
	return orders.CalculateCompanyDeliveryDate(logicalNow, configuration)
}

func validPreparedReplacementDetail(
	detail ClaimDetail,
	replacementID, adminUserID int64,
	plannedDeliveryDate, preparedAt time.Time,
) bool {
	replacement := detail.Replacement
	if detail.Summary.Claim.Status != ClaimStatusAccepted || detail.Outcome == nil ||
		detail.Outcome.OutcomeType != ClaimOutcomeReplacement || detail.CreditNote != nil ||
		replacement == nil || replacement.ID != replacementID || replacement.Status != ReplacementStatusPrepared ||
		replacement.PlannedDeliveryDate == nil ||
		replacement.PlannedDeliveryDate.Format("2006-01-02") != plannedDeliveryDate.Format("2006-01-02") ||
		replacement.PreparedByAdminUserID == nil || *replacement.PreparedByAdminUserID != adminUserID ||
		replacement.PreparedAt == nil || !replacement.PreparedAt.Equal(preparedAt) ||
		replacement.DeliveredByAdminUserID != nil || replacement.DeliveredAt != nil || len(replacement.Events) != 2 {
		return false
	}
	event := replacement.Events[1]
	return event.EventType == ReplacementEventPrepared && event.AdminUserID == adminUserID &&
		event.ReplacementID == replacementID && event.CreatedAt.Equal(preparedAt)
}

func (service *Service) DeliverReplacement(
	ctx context.Context,
	command DeliverReplacementCommand,
) (ClaimDetail, error) {
	if command.AdminUserID <= 0 {
		return ClaimDetail{}, ErrAdminNotAllowed
	}
	if command.ReplacementID <= 0 {
		return ClaimDetail{}, ErrReplacementNotFound
	}

	var detail ClaimDetail
	err := service.transactions.WithinTransaction(ctx, func(store TransactionStore) error {
		if err := store.LockAdmin(ctx, command.AdminUserID); err != nil {
			return err
		}
		replacement, err := store.LockReplacement(ctx, command.ReplacementID)
		if err != nil {
			return err
		}
		if replacement.Status != ReplacementStatusPrepared {
			return ErrInvalidReplacementTransition
		}
		// La livraison termine seulement le lifecycle logistique. Le Stock a déjà
		// été consommé à la préparation et la Claim reste ACCEPTED.
		if replacement.ProductID == nil || replacement.PlannedDeliveryDate == nil ||
			replacement.PreparedByAdminUserID == nil || replacement.PreparedAt == nil ||
			replacement.DeliveredByAdminUserID != nil || replacement.DeliveredAt != nil {
			return errors.New("claims service: prepared Replacement is inconsistent")
		}
		logicalNow, err := store.CurrentTime(ctx)
		if err != nil {
			return err
		}
		if err := store.UpdateReplacementDelivered(ctx, DeliverReplacementRecord{
			ReplacementID: replacement.ID, AdminUserID: command.AdminUserID, DeliveredAt: logicalNow,
		}); err != nil {
			return err
		}
		if _, err := store.InsertReplacementEvent(ctx, CreateReplacementEventRecord{
			ReplacementID: replacement.ID, EventType: ReplacementEventDelivered,
			AdminUserID: command.AdminUserID, CreatedAt: logicalNow,
		}); err != nil {
			return err
		}
		detail, err = store.LoadClaimDetail(ctx, replacement.ClaimID)
		if err != nil {
			return err
		}
		if err := validateClaimDetail(detail); err != nil {
			return err
		}
		if !validDeliveredReplacementDetail(detail, replacement, command.AdminUserID, logicalNow) {
			return errors.New("claims service: delivered Replacement detail is inconsistent")
		}
		return nil
	})
	if err != nil {
		return ClaimDetail{}, err
	}
	return detail, nil
}

func validDeliveredReplacementDetail(
	detail ClaimDetail,
	locked LockedReplacement,
	adminUserID int64,
	deliveredAt time.Time,
) bool {
	replacement := detail.Replacement
	if detail.Summary.Claim.Status != ClaimStatusAccepted || detail.Outcome == nil ||
		detail.Outcome.OutcomeType != ClaimOutcomeReplacement || detail.CreditNote != nil ||
		replacement == nil || replacement.ID != locked.ID || replacement.Status != ReplacementStatusDelivered ||
		replacement.PlannedDeliveryDate == nil || locked.PlannedDeliveryDate == nil ||
		replacement.PlannedDeliveryDate.Format("2006-01-02") != locked.PlannedDeliveryDate.Format("2006-01-02") ||
		replacement.PreparedByAdminUserID == nil || locked.PreparedByAdminUserID == nil ||
		*replacement.PreparedByAdminUserID != *locked.PreparedByAdminUserID ||
		replacement.PreparedAt == nil || locked.PreparedAt == nil || !replacement.PreparedAt.Equal(*locked.PreparedAt) ||
		replacement.DeliveredByAdminUserID == nil || *replacement.DeliveredByAdminUserID != adminUserID ||
		replacement.DeliveredAt == nil || !replacement.DeliveredAt.Equal(deliveredAt) || len(replacement.Events) != 3 {
		return false
	}
	event := replacement.Events[2]
	return event.EventType == ReplacementEventDelivered && event.AdminUserID == adminUserID &&
		event.ReplacementID == locked.ID && event.CreatedAt.Equal(deliveredAt)
}

func (service *Service) resolveClaim(
	ctx context.Context,
	adminUserID, claimID int64,
	status ClaimStatus,
	decisionComment *string,
	outcomeType ClaimOutcomeType,
) (ClaimDetail, error) {
	var detail ClaimDetail
	err := service.transactions.WithinTransaction(ctx, func(store TransactionStore) error {
		if err := store.LockAdmin(ctx, adminUserID); err != nil {
			return err
		}
		claim, err := store.LockClaim(ctx, claimID)
		if err != nil {
			return err
		}
		if claim.Status != ClaimStatusOpen {
			return ErrClaimAlreadyResolved
		}
		// Le verrou rend la décision terminale : un seul Admin peut faire sortir la
		// Claim de OPEN. Une acceptation crée exactement un outcome spécialisé ; un
		// refus clôt le dossier sans outcome.
		var creditNoteRecord *CreateCreditNoteRecord
		var replacementRecord *CreateReplacementRecord
		if status == ClaimStatusAccepted && outcomeType == ClaimOutcomeCreditNote {
			// La Claim reste le dossier métier ; son outcome accepté matérialise un
			// Credit Note financier séparé, rattaché à l'Invoice source. L'avoir
			// conserve le montant marginal calculé depuis le snapshot OrderItem sans
			// modifier les totaux historiques de cette Invoice.
			order, err := store.LockOrder(ctx, claim.OrderID)
			if err != nil {
				return err
			}
			if order.Status != orders.OrderStatusDelivered {
				return errors.New("claims service: Credit Note Order is not delivered")
			}
			if err := store.LockCreditOwner(ctx, order.OwnerUserID, order.OwnerCompanyID); err != nil {
				return err
			}
			item, err := store.LockOrderItem(ctx, claim.OrderID, claim.OrderItemID)
			if err != nil {
				return err
			}
			sourceInvoiceID, err := store.LockSourceInvoice(ctx, claim.OrderID)
			if err != nil {
				return err
			}
			quantities, err := store.LoadAcceptedCreditQuantityRange(ctx, claim.OrderItemID, claim.ClaimedQuantity)
			if err != nil {
				return err
			}
			// Un avoir partiel est la différence entre les TTC arrondis des
			// quantités cumulées après et avant cette Claim. Cette marge préserve
			// le total de la ligne malgré les centimes indivisibles entre Claims.
			after, err := orders.LineTTCCentsForPricingModel(quantities.After, item.ProductUnit,
				item.PricingModel, item.PackageWeightKG, item.UnitPrice, item.VATRate)
			if err != nil {
				return errors.New("claims service: calculate Credit Note total")
			}
			amount := after
			if quantities.Before != nil {
				before, err := orders.LineTTCCentsForPricingModel(*quantities.Before, item.ProductUnit,
					item.PricingModel, item.PackageWeightKG, item.UnitPrice, item.VATRate)
				if err != nil {
					return errors.New("claims service: calculate previous Credit Note total")
				}
				amount, err = after.Subtract(before)
				if err != nil {
					return errors.New("claims service: calculate marginal Credit Note amount")
				}
			}
			if !amount.AtLeastInt64(1) {
				return ErrCreditNoteAmountTooSmall
			}
			creditNoteRecord = &CreateCreditNoteRecord{
				SourceInvoiceID: sourceInvoiceID, OwnerUserID: order.OwnerUserID,
				OwnerCompanyID: order.OwnerCompanyID, InitialAmount: amount,
				CreatedByAdminUserID: adminUserID,
			}
		} else if status == ClaimStatusAccepted && outcomeType == ClaimOutcomeReplacement {
			// L'affichage du Replacement reste fondé sur les snapshots OrderItem. Le
			// Product courant n'intervient ici que comme ressource logistique encore
			// référencée ; son verrou empêche sa suppression pendant la matérialisation.
			order, err := store.LockOrder(ctx, claim.OrderID)
			if err != nil {
				return err
			}
			if order.Status != orders.OrderStatusDelivered {
				return errors.New("claims service: Replacement Order is not delivered")
			}
			item, err := store.LockOrderItem(ctx, claim.OrderID, claim.OrderItemID)
			if err != nil {
				return err
			}
			if item.ProductID == nil {
				return ErrReplacementProductUnavailable
			}
			if err := store.LockReplacementProduct(ctx, *item.ProductID); err != nil {
				return err
			}
			if err := orders.ValidateQuantityForPricingModel(claim.ClaimedQuantity, item.ProductUnit, item.PricingModel); err != nil {
				return errors.New("claims service: invalid Replacement quantity")
			}
			replacementRecord = &CreateReplacementRecord{
				ProductID: *item.ProductID, ProductReference: item.ProductReference,
				ProductName: item.ProductName, ProductUnit: item.ProductUnit,
				Quantity: claim.ClaimedQuantity, DeliveryAddress: order.DeliveryAddress,
				DeliveryPostalCode: order.DeliveryPostalCode, DeliveryLocality: order.DeliveryLocality,
				DeliveryCountry: order.DeliveryCountry, CreatedByAdminUserID: adminUserID,
			}
		}
		resolved, err := store.ResolveClaim(ctx, ResolveClaimRecord{
			ClaimID: claimID, Status: status, ResolvedByAdminUserID: adminUserID,
			DecisionComment: decisionComment,
		})
		if err != nil {
			return err
		}
		if resolved.ResolvedAt == nil {
			return errors.New("claims service: resolved Claim has no resolution timestamp")
		}
		if status == ClaimStatusAccepted {
			outcome, err := store.InsertClaimOutcome(ctx, CreateClaimOutcomeRecord{
				ClaimID: claimID, OutcomeType: outcomeType, CreatedByAdminUserID: adminUserID,
				CreatedAt: *resolved.ResolvedAt,
			})
			if err != nil {
				return err
			}
			if creditNoteRecord != nil {
				creditNoteRecord.ClaimOutcomeID = outcome.ID
				creditNoteRecord.CreatedAt = *resolved.ResolvedAt
				if _, err := store.InsertCreditNote(ctx, *creditNoteRecord); err != nil {
					return err
				}
			} else if replacementRecord != nil {
				replacementRecord.ClaimOutcomeID = outcome.ID
				replacementRecord.CreatedAt = *resolved.ResolvedAt
				replacement, err := store.InsertReplacement(ctx, *replacementRecord)
				if err != nil {
					return err
				}
				if _, err := store.InsertReplacementEvent(ctx, CreateReplacementEventRecord{
					ReplacementID: replacement.ID, EventType: ReplacementEventCreated, AdminUserID: adminUserID,
					CreatedAt: *resolved.ResolvedAt,
				}); err != nil {
					return err
				}
			}
		}
		eventType := ClaimEventRefused
		if status == ClaimStatusAccepted {
			eventType = ClaimEventAccepted
		}
		if _, err := store.InsertClaimEvent(ctx, CreateClaimEventRecord{
			ClaimID: claimID, EventType: eventType, CreatedByAdminUserID: adminUserID,
			CreatedAt: *resolved.ResolvedAt,
		}); err != nil {
			return err
		}
		detail, err = store.LoadClaimDetail(ctx, claimID)
		if err != nil {
			return err
		}
		if err := validateClaimDetail(detail); err != nil {
			return err
		}
		if detail.Summary.Claim.Status != status ||
			(status == ClaimStatusAccepted && detail.Outcome.OutcomeType != outcomeType) {
			return errors.New("claims service: resolved Claim detail is inconsistent")
		}
		return nil
	})
	if err != nil {
		return ClaimDetail{}, err
	}
	return detail, nil
}

func (service *Service) ListClaims(ctx context.Context, filter ClaimFilter) (ClaimPage, error) {
	if _, err := claimOffset(filter); err != nil {
		return ClaimPage{}, err
	}
	return service.reader.ListClaims(ctx, filter)
}

func (service *Service) GetClaim(ctx context.Context, claimID int64) (ClaimDetail, error) {
	if claimID <= 0 {
		return ClaimDetail{}, ErrClaimNotFound
	}
	detail, err := service.reader.GetClaim(ctx, claimID)
	if err != nil {
		return ClaimDetail{}, err
	}
	events, err := service.reader.ListClaimEvents(ctx, claimID)
	if err != nil {
		return ClaimDetail{}, err
	}
	detail.Events = events
	detail.Outcome, err = service.reader.GetClaimOutcome(ctx, claimID)
	if err != nil {
		return ClaimDetail{}, err
	}
	if detail.Outcome != nil {
		switch detail.Outcome.OutcomeType {
		case ClaimOutcomeCreditNote:
			detail.CreditNote, err = service.reader.GetCreditNote(ctx, detail.Outcome.ID)
		case ClaimOutcomeReplacement:
			detail.Replacement, err = service.reader.GetReplacement(ctx, detail.Outcome.ID)
			if err == nil && detail.Replacement != nil {
				detail.Replacement.Events, err = service.reader.ListReplacementEvents(ctx, detail.Replacement.ID)
			}
		}
		if err != nil {
			return ClaimDetail{}, err
		}
	}
	if err := validateClaimDetail(detail); err != nil {
		return ClaimDetail{}, err
	}
	return detail, nil
}

func validateAcceptClaimCommand(command AcceptClaimCommand) error {
	if command.AdminUserID <= 0 {
		return ErrAdminNotAllowed
	}
	if command.ClaimID <= 0 {
		return ErrClaimNotFound
	}
	if !command.OutcomeType.Valid() {
		return ErrInvalidOutcome
	}
	return validateDecisionComment(command.DecisionComment)
}

func validateRefuseClaimCommand(command RefuseClaimCommand) error {
	if command.AdminUserID <= 0 {
		return ErrAdminNotAllowed
	}
	if command.ClaimID <= 0 {
		return ErrClaimNotFound
	}
	return validateDecisionComment(command.DecisionComment)
}

func validateDecisionComment(comment *string) error {
	if comment != nil && (!utf8.ValidString(*comment) || utf8.RuneCountInString(*comment) > 1000) {
		return ErrInvalidDecisionComment
	}
	return nil
}

func validateClaimDetail(detail ClaimDetail) error {
	claim := detail.Summary.Claim
	// Cette validation maintient les deux machines d'état séparées : seul
	// ACCEPTED possède un outcome, tandis que le statut du Replacement évolue
	// indépendamment dans la matérialisation logistique.
	switch claim.Status {
	case ClaimStatusOpen, ClaimStatusRefused:
		if detail.Outcome != nil || detail.CreditNote != nil || detail.Replacement != nil {
			return errors.New("claims service: non-accepted Claim has a materialized outcome")
		}
	case ClaimStatusAccepted:
		if detail.Outcome == nil || detail.Outcome.ClaimID != claim.ID || !detail.Outcome.OutcomeType.Valid() {
			return errors.New("claims service: accepted Claim outcome is inconsistent")
		}
		if detail.Outcome.OutcomeType == ClaimOutcomeReplacement {
			if detail.CreditNote != nil || !validReplacement(detail) {
				return errors.New("claims service: accepted Replacement is inconsistent")
			}
		} else if detail.Replacement != nil || detail.CreditNote == nil || detail.CreditNote.ClaimOutcomeID != detail.Outcome.ID ||
			detail.CreditNote.SourceInvoiceID <= 0 || detail.CreditNote.CreatedByAdminUserID != detail.Outcome.CreatedByAdminUserID ||
			!detail.CreditNote.CreatedAt.Equal(detail.Outcome.CreatedAt) ||
			(detail.CreditNote.OwnerUserID == nil) == (detail.CreditNote.OwnerCompanyID == nil) ||
			!detail.CreditNote.InitialAmount.AtLeastInt64(1) {
			return errors.New("claims service: accepted Credit Note is inconsistent")
		} else if _, err := detail.CreditNote.InitialAmount.Subtract(detail.CreditNote.RemainingAmount); err != nil {
			return errors.New("claims service: Credit Note balance is inconsistent")
		}
	default:
		return errors.New("claims service: Claim status is inconsistent")
	}
	return nil
}

func validReplacement(detail ClaimDetail) bool {
	replacement, outcome := detail.Replacement, detail.Outcome
	if replacement == nil || replacement.ID <= 0 || replacement.ClaimOutcomeID != outcome.ID ||
		replacement.ProductReference == "" ||
		replacement.ProductName == "" || replacement.ProductUnit == "" || replacement.DeliveryAddress == "" ||
		replacement.DeliveryPostalCode == "" || replacement.DeliveryLocality == "" || replacement.DeliveryCountry == "" ||
		replacement.CreatedByAdminUserID != outcome.CreatedByAdminUserID || !replacement.CreatedAt.Equal(outcome.CreatedAt) ||
		replacement.UpdatedAt.Before(replacement.CreatedAt) || !replacement.Status.Valid() ||
		replacement.ProductReference != detail.Item.ProductReference || replacement.ProductName != detail.Item.ProductName ||
		replacement.ProductUnit != detail.Item.ProductUnit ||
		replacement.Quantity.PostgreSQLString() != detail.Summary.Claim.ClaimedQuantity.PostgreSQLString() {
		return false
	}
	if err := orders.ValidateQuantityForUnit(replacement.Quantity, replacement.ProductUnit); err != nil {
		return false
	}
	wantEvents := []ReplacementEventType{ReplacementEventCreated}
	switch replacement.Status {
	case ReplacementStatusPending:
		if replacement.ProductID == nil || replacement.PlannedDeliveryDate != nil ||
			replacement.PreparedByAdminUserID != nil || replacement.PreparedAt != nil ||
			replacement.DeliveredByAdminUserID != nil || replacement.DeliveredAt != nil {
			return false
		}
	case ReplacementStatusPrepared:
		wantEvents = append(wantEvents, ReplacementEventPrepared)
		if replacement.ProductID == nil || replacement.PlannedDeliveryDate == nil ||
			replacement.PreparedByAdminUserID == nil || replacement.PreparedAt == nil ||
			replacement.DeliveredByAdminUserID != nil || replacement.DeliveredAt != nil {
			return false
		}
	case ReplacementStatusDelivered:
		wantEvents = append(wantEvents, ReplacementEventPrepared, ReplacementEventDelivered)
		if replacement.PlannedDeliveryDate == nil || replacement.PreparedByAdminUserID == nil ||
			replacement.PreparedAt == nil || replacement.DeliveredByAdminUserID == nil || replacement.DeliveredAt == nil {
			return false
		}
	}
	if len(replacement.Events) != len(wantEvents) {
		return false
	}
	for index, event := range replacement.Events {
		if event.ID <= 0 || event.AdminUserID <= 0 || event.ReplacementID != replacement.ID || event.EventType != wantEvents[index] {
			return false
		}
	}
	created := replacement.Events[0]
	if created.AdminUserID != replacement.CreatedByAdminUserID || !created.CreatedAt.Equal(replacement.CreatedAt) {
		return false
	}
	if replacement.Status == ReplacementStatusPrepared || replacement.Status == ReplacementStatusDelivered {
		prepared := replacement.Events[1]
		if prepared.AdminUserID != *replacement.PreparedByAdminUserID ||
			!prepared.CreatedAt.Equal(*replacement.PreparedAt) {
			return false
		}
	}
	if replacement.Status == ReplacementStatusDelivered {
		delivered := replacement.Events[2]
		if delivered.AdminUserID != *replacement.DeliveredByAdminUserID ||
			!delivered.CreatedAt.Equal(*replacement.DeliveredAt) {
			return false
		}
	}
	return true
}

func validateCreateClaimCommand(command CreateClaimCommand) (orders.Quantity, error) {
	if command.AdminUserID <= 0 {
		return orders.Quantity{}, ErrAdminNotAllowed
	}
	if command.OrderID <= 0 {
		return orders.Quantity{}, ErrOrderNotFound
	}
	if command.OrderItemID <= 0 {
		return orders.Quantity{}, ErrOrderItemNotFound
	}
	if !command.Reason.Valid() {
		return orders.Quantity{}, ErrInvalidReason
	}
	if command.Description != nil {
		if !utf8.ValidString(*command.Description) || utf8.RuneCountInString(*command.Description) > 1000 {
			return orders.Quantity{}, ErrDescriptionTooLong
		}
	}
	if command.Reason == ClaimReasonOther && (command.Description == nil || strings.TrimSpace(*command.Description) == "") {
		return orders.Quantity{}, ErrDescriptionRequired
	}
	quantity, err := orders.ParseQuantity(command.ClaimedQuantity)
	if err != nil {
		return orders.Quantity{}, ErrInvalidQuantity
	}
	return quantity, nil
}

func claimOffset(filter ClaimFilter) (int64, error) {
	if filter.Page < 1 || filter.Limit < 1 || filter.Limit > 100 ||
		(filter.Status != nil && !filter.Status.Valid()) ||
		(filter.OrderID != nil && *filter.OrderID <= 0) ||
		(filter.OrderNumber != nil && !validClaimOrderNumber(*filter.OrderNumber)) ||
		(filter.OrderID != nil && filter.OrderNumber != nil) {
		return 0, ErrInvalidClaimFilter
	}
	page, limit := int64(filter.Page-1), int64(filter.Limit)
	if page > math.MaxInt64/limit {
		return 0, ErrInvalidClaimFilter
	}
	return page * limit, nil
}

var claimOrderNumberPattern = regexp.MustCompile(`^FS-[0-9]{8}-[A-Z0-9]{6}$`)

func validClaimOrderNumber(value string) bool { return claimOrderNumberPattern.MatchString(value) }
