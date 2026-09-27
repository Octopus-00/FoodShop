import { ClientLinePricingModel, ClientPaymentMode, ClientPaymentStatus, HistoricalProductUnit } from './client-orders.models';

export type ClientInvoiceProductUnit = HistoricalProductUnit;

// Seller, customer, adresse, lignes et totaux appartiennent au document émis : le frontend ne
// les reconstruit ni depuis le profil actuel ni depuis le catalogue courant.
export interface ClientInvoice {
  readonly id: string;
  readonly invoiceNumber: string;
  readonly invoiceDate: string;
  readonly issuedAt: Date;
  readonly orderNumber: string;
  readonly seller: ClientInvoiceSeller;
  readonly customer: ClientInvoiceCustomer;
  readonly billingAddress: ClientInvoiceAddress;
  readonly paymentMode: ClientPaymentMode;
  readonly paymentStatus: ClientPaymentStatus;
  readonly items: readonly ClientInvoiceItem[];
  readonly vatSummaries: readonly ClientInvoiceVATSummary[];
  readonly totals: ClientInvoiceTotals;
  readonly hasPdf: boolean;
}

export interface ClientInvoiceSeller {
  readonly legalName: string;
  readonly address: string;
  readonly postalCode: string;
  readonly locality: string;
  readonly country: string;
  readonly uid: string | null;
  readonly vatNumber: string | null;
  readonly email: string;
  readonly phone: string;
  readonly hasLogo: boolean;
}

export interface ClientInvoiceCustomer {
  readonly number: string | null;
  readonly name: string | null;
  readonly email: string | null;
  readonly phone: string | null;
}

export interface ClientInvoiceAddress {
  readonly address: string;
  readonly postalCode: string;
  readonly locality: string;
  readonly country: string;
}

export interface ClientInvoiceItem {
  readonly id: string;
  readonly productId: string | null;
  readonly productReference: string;
  readonly productName: string;
  readonly productDetail: string | null;
  readonly productOrigin: string | null;
  readonly productUnit: ClientInvoiceProductUnit;
  readonly quantity: string;
  readonly unitPriceCents: string;
  readonly vatRate: string;
  readonly lineHtExactCents: string;
  readonly totalHtCents: string;
  readonly totalVatCents: string;
  readonly totalTtcCents: string;
  readonly pricingModel: ClientLinePricingModel;
  readonly packageWeightKg: string | null;
}

export interface ClientInvoiceVATSummary {
  // Chaque groupe conserve taux, base imposable et montant de TVA tels qu'émis.
  readonly vatRate: string;
  readonly taxableBaseExactCents: string;
  readonly taxableBaseCents: string;
  readonly vatAmountCents: string;
}

export interface ClientInvoiceTotals {
  readonly totalHtCents: string;
  readonly totalVatCents: string;
  readonly cashRoundingCents: string;
  readonly totalTtcCents: string;
  readonly creditAppliedCents: string;
  readonly amountDueCents: string;
  readonly totalTtcRoundingPolicy: 'CENT' | 'CASH_0_05';
}
