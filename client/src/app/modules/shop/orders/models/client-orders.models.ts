export type ClientOrderStatus =
  | 'PENDING'
  | 'VALIDATED'
  | 'PREPARATION'
  | 'DELIVERY'
  | 'DELIVERED'
  | 'CANCELLED';

export type ClientPaymentMode = 'INVOICE' | 'DELIVERY';
export type ClientPaymentStatus = 'PENDING' | 'PAID' | 'OVERDUE';
export type ClientLinePricingModel = 'LEGACY' | 'PACKAGE_V2';
export type HistoricalProductUnit = 'KG' | 'G' | 'L' | 'ML' | 'PIECE' | 'BOUTEILLE' | 'COLIS';
export type PublicOrderEventType =
  | 'CREATED'
  | 'VALIDATED'
  | 'PREPARATION_STARTED'
  | 'DELIVERY_STARTED'
  | 'DELIVERED'
  | 'CANCELLED';

// id est l'identifiant technique utilisé par les routes/API ; orderNumber est la référence
// métier lisible présentée au client.
export interface ClientOrderSummary {
  readonly id: string;
  readonly orderNumber: string;
  readonly createdAt: Date;
  readonly status: ClientOrderStatus;
  readonly paymentMode: ClientPaymentMode;
  readonly paymentStatus: ClientPaymentStatus;
  readonly totalTtcCents: string;
}

export interface ClientOrderPage {
  readonly items: readonly ClientOrderSummary[];
  readonly page: number;
  readonly limit: number;
  readonly total: string;
}

// Une ligne est le snapshot conservé lors de la commande. Elle reste lisible si le Product
// courant est ensuite renommé, désactivé, modifié ou supprimé.
export interface ClientOrderItem {
  readonly productReference: string;
  readonly productName: string;
  readonly productDetail: string | null;
  readonly productOrigin: string | null;
  readonly productUnit: HistoricalProductUnit;
  readonly quantity: string;
  readonly unitPriceCents: number;
  readonly vatRate: string;
  readonly lineHtExactCents: string;
  readonly lineTotalCents: string;
  readonly pricingModel: ClientLinePricingModel;
  readonly packageWeightKg: string | null;
}

// Le statut résume l'état courant ; les événements racontent la chronologie qui y a conduit.
export interface PublicOrderEvent {
  readonly eventType: PublicOrderEventType;
  readonly createdAt: Date;
}

export interface ClientOrderDetail extends ClientOrderSummary {
  readonly customer: {
    readonly number: string | null;
    readonly name: string | null;
    readonly email: string | null;
    readonly phone: string | null;
  };
  readonly deliveryAddress: {
    readonly address: string;
    readonly postalCode: string;
    readonly locality: string;
    readonly country: string;
  };
  readonly items: readonly ClientOrderItem[];
  readonly totals: {
    readonly totalHtExactCents: string;
    readonly totalHtCents: string;
    readonly totalVatCents: string;
    readonly cashRoundingCents: string;
    readonly totalTtcCents: string;
    readonly totalTtcRoundingPolicy: 'CENT' | 'CASH_0_05';
  };
  readonly timeline: readonly PublicOrderEvent[];
}
