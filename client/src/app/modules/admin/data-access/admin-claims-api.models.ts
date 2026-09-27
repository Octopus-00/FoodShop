// Une Claim cible une ligne historique de commande, puis peut recevoir une décision et un traitement concret distincts.
export type AdminClaimReason =
  | 'MISSING_PRODUCT'
  | 'WRONG_PRODUCT'
  | 'QUALITY_PROBLEM'
  | 'WEIGHT_PROBLEM'
  | 'DAMAGED_PRODUCT'
  | 'OTHER';

export type AdminClaimStatus = 'OPEN' | 'ACCEPTED' | 'REFUSED';
export type AdminClaimEventType = 'CREATED' | 'ACCEPTED' | 'REFUSED';
export type AdminClaimOutcomeType = 'CREDIT_NOTE' | 'REPLACEMENT';
export type AdminReplacementStatus = 'PENDING' | 'PREPARED' | 'DELIVERED';
export type AdminReplacementEventType = 'CREATED' | 'PREPARED' | 'DELIVERED';
export type AdminReplacementProductUnit = 'PIECE' | 'KG' | 'G' | 'L' | 'ML' | 'BOUTEILLE' | 'COLIS';

export interface AdminCreateClaimRequest {
  readonly order_id: string;
  readonly order_item_id: string;
  readonly claimed_quantity: string;
  readonly reason: AdminClaimReason;
  readonly description: string | null;
}

export interface AdminAcceptClaimRequest {
  readonly outcome: {
    readonly type: AdminClaimOutcomeType;
  };
  readonly decision_comment: string | null;
}

export interface AdminRefuseClaimRequest {
  readonly decision_comment: string | null;
}

export interface AdminClaimDto {
  readonly id: string;
  readonly order_id: string;
  readonly order_item_id: string;
  readonly reason: AdminClaimReason;
  readonly description: string | null;
  readonly status: AdminClaimStatus;
  readonly claimed_quantity: string;
  readonly created_by_admin_user_id: string;
  readonly created_at: string;
  readonly updated_at: string;
  readonly resolved_at: string | null;
  readonly resolved_by_admin_user_id: string | null;
  readonly decision_comment: string | null;
}

export interface AdminClaimOrderDto {
  readonly number: string;
  readonly customer_user_id: string;
  readonly company_id: string | null;
  readonly created_by_user_id: string;
  readonly customer_number: string | null;
  readonly customer_name: string | null;
  readonly customer_email: string | null;
  readonly customer_phone: string | null;
}

export interface AdminClaimSummaryItemDto {
  readonly product_reference: string;
  readonly product_name: string;
  readonly product_unit: string;
  readonly ordered_quantity: string;
}

/** Snapshot OrderItem : les informations produit et l'unité ne sont pas reconstruites depuis le catalogue courant. */
export interface AdminClaimDetailItemDto extends AdminClaimSummaryItemDto {
  readonly product_detail: string | null;
  readonly product_origin: string | null;
  readonly unit_price_cents: number;
  readonly vat_rate: string;
  readonly line_ht_exact_cents: string;
  readonly line_total_cents: string;
}

export interface AdminClaimSummaryDto {
  readonly claim: AdminClaimDto;
  readonly order: AdminClaimOrderDto;
  readonly item: AdminClaimSummaryItemDto;
}

export interface AdminClaimsPageDto {
  readonly items: readonly AdminClaimSummaryDto[];
  readonly page: number;
  readonly limit: number;
  readonly total: string;
}

export interface AdminClaimEventDto {
  readonly id: string;
  readonly claim_id: string;
  readonly event_type: AdminClaimEventType;
  readonly created_by_admin_user_id: string;
  readonly created_at: string;
}

// La décision résout la Claim ; l'outcome décrit l'exécution accordée après une acceptation.
export interface AdminClaimOutcomeDto {
  readonly id: string;
  readonly claim_id: string;
  readonly type: AdminClaimOutcomeType;
  readonly created_by_admin_user_id: string;
  readonly created_at: string;
}

export interface AdminCreditNoteDto {
  readonly id: string;
  readonly claim_outcome_id: string;
  readonly source_invoice_id: string;
  readonly owner_user_id: string | null;
  readonly owner_company_id: string | null;
  readonly initial_amount_cents: string;
  readonly remaining_amount_cents: string;
  readonly created_by_admin_user_id: string;
  readonly created_at: string;
}

export interface AdminReplacementEventDto {
  readonly id: string;
  readonly replacement_id: string;
  readonly event_type: AdminReplacementEventType;
  readonly admin_user_id: string;
  readonly created_at: string;
}

// Le Replacement conserve son produit, sa quantité, son unité et sa chronologie logistique propres.
export interface AdminReplacementDto {
  readonly id: string;
  readonly claim_outcome_id: string;
  readonly product_id: string | null;
  readonly product_reference: string;
  readonly product_name: string;
  readonly product_unit: AdminReplacementProductUnit;
  readonly quantity: string;
  readonly delivery_address: string;
  readonly delivery_postal_code: string;
  readonly delivery_locality: string;
  readonly delivery_country: string;
  readonly status: AdminReplacementStatus;
  readonly planned_delivery_date: string | null;
  readonly created_by_admin_user_id: string;
  readonly created_at: string;
  readonly updated_at: string;
  readonly prepared_by_admin_user_id: string | null;
  readonly prepared_at: string | null;
  readonly delivered_by_admin_user_id: string | null;
  readonly delivered_at: string | null;
  readonly events: readonly AdminReplacementEventDto[];
}

export interface AdminClaimDetailDto {
  readonly claim: AdminClaimDto;
  readonly order: AdminClaimOrderDto;
  readonly item: AdminClaimDetailItemDto;
  readonly events: readonly AdminClaimEventDto[];
  readonly outcome: AdminClaimOutcomeDto | null;
  readonly credit_note: AdminCreditNoteDto | null;
  readonly replacement: AdminReplacementDto | null;
}

export interface AdminClaim extends Omit<AdminClaimDto, 'created_at' | 'updated_at' | 'resolved_at'> {
  readonly createdAt: Date;
  readonly updatedAt: Date;
  readonly resolvedAt: Date | null;
}

export interface AdminClaimOrder {
  readonly number: string;
  readonly customerUserId: string;
  readonly companyId: string | null;
  readonly createdByUserId: string;
  readonly customerNumber: string | null;
  readonly customerName: string | null;
  readonly customerEmail: string | null;
  readonly customerPhone: string | null;
}

export interface AdminClaimSummaryItem {
  readonly productReference: string;
  readonly productName: string;
  readonly productUnit: string;
  readonly orderedQuantity: string;
}

export interface AdminClaimDetailItem extends AdminClaimSummaryItem {
  readonly productDetail: string | null;
  readonly productOrigin: string | null;
  readonly unitPriceCents: number;
  readonly vatRate: string;
  readonly lineHTExactCents: string;
  readonly lineTotalCents: string;
}

export interface AdminClaimSummary {
  readonly claim: AdminClaim;
  readonly order: AdminClaimOrder;
  readonly item: AdminClaimSummaryItem;
}

export interface AdminClaimsPage {
  readonly items: readonly AdminClaimSummary[];
  readonly page: number;
  readonly limit: number;
  readonly total: string;
}

export interface AdminClaimEvent {
  readonly id: string;
  readonly claimId: string;
  readonly eventType: AdminClaimEventType;
  readonly createdByAdminUserId: string;
  readonly createdAt: Date;
}

export interface AdminClaimOutcome {
  readonly id: string;
  readonly claimId: string;
  readonly type: AdminClaimOutcomeType;
  readonly createdByAdminUserId: string;
  readonly createdAt: Date;
}

export interface AdminCreditNote {
  readonly id: string;
  readonly claimOutcomeId: string;
  readonly sourceInvoiceId: string;
  readonly ownerUserId: string | null;
  readonly ownerCompanyId: string | null;
  readonly initialAmountCents: string;
  readonly remainingAmountCents: string;
  readonly createdByAdminUserId: string;
  readonly createdAt: Date;
}

export interface AdminReplacementEvent {
  readonly id: string;
  readonly replacementId: string;
  readonly eventType: AdminReplacementEventType;
  readonly adminUserId: string;
  readonly createdAt: Date;
}

export interface AdminReplacement {
  readonly id: string;
  readonly claimOutcomeId: string;
  readonly productId: string | null;
  readonly productReference: string;
  readonly productName: string;
  readonly productUnit: AdminReplacementProductUnit;
  readonly quantity: string;
  readonly deliveryAddress: string;
  readonly deliveryPostalCode: string;
  readonly deliveryLocality: string;
  readonly deliveryCountry: string;
  readonly status: AdminReplacementStatus;
  readonly plannedDeliveryDate: string | null;
  readonly createdByAdminUserId: string;
  readonly createdAt: Date;
  readonly updatedAt: Date;
  readonly preparedByAdminUserId: string | null;
  readonly preparedAt: Date | null;
  readonly deliveredByAdminUserId: string | null;
  readonly deliveredAt: Date | null;
  readonly events: readonly AdminReplacementEvent[];
}

export interface AdminClaimDetail {
  readonly claim: AdminClaim;
  readonly order: AdminClaimOrder;
  readonly item: AdminClaimDetailItem;
  readonly events: readonly AdminClaimEvent[];
  readonly outcome: AdminClaimOutcome | null;
  readonly creditNote: AdminCreditNote | null;
  readonly replacement: AdminReplacement | null;
}

export interface AdminClaimsQuery {
  readonly page: number;
  readonly limit: number;
  readonly status: AdminClaimStatus | null;
  readonly orderNumber: string | null;
}
