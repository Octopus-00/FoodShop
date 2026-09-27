// Le solde courant et les mouvements constituent deux vues du même suivi d'emballages Company.
export type PackagingMovementType = 'DELIVERY' | 'RETURN' | 'ADJUSTMENT' | 'OPENING_BALANCE';

export interface PackagingBalanceItem {
  readonly packagingTypeId: string;
  readonly name: string;
  readonly unitValueCents: number;
  readonly active: boolean;
  readonly sortOrder: number;
  readonly balance: bigint;
}

export interface PackagingMovement {
  readonly id: string;
  readonly packagingTypeId: string;
  readonly packagingTypeName: string;
  readonly movementType: PackagingMovementType;
  readonly quantityDelta: bigint;
  readonly occurredAt: string;
  readonly orderId: string | null;
  readonly reason: string | null;
  readonly createdByUserId: string;
  readonly createdAt: string;
}

export interface CreatePackagingMovementRequest {
  readonly packaging_type_id: string;
  readonly movement_type: Exclude<PackagingMovementType, 'DELIVERY'>;
  readonly quantity?: number;
  readonly quantity_delta?: number;
  readonly occurred_at: string;
  readonly reason: string;
}

export interface CreatedPackagingMovement {
  readonly movement: PackagingMovement;
  readonly balance: bigint;
}
