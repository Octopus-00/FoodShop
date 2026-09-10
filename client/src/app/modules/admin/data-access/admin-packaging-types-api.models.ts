export interface AdminPackagingTypeDto {
  readonly id: string;
  readonly name: string;
  readonly unit_value_cents: number;
  readonly active: boolean;
  readonly sort_order: number;
}

export interface AdminPackagingType {
  readonly id: string;
  readonly name: string;
  readonly unitValueCents: number;
  readonly sortOrder: number;
}

export interface AdminDeliveredPackagingInput {
  readonly packagingTypeId: string;
  readonly deliveredQuantity: number;
  readonly returnedQuantity: number;
}
