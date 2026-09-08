export interface ProfileDto {
  readonly customer_number: string | null;
  readonly first_name: string;
  readonly last_name: string;
  readonly email: string;
  readonly phone: string | null;
  readonly address: string | null;
  readonly postal_code: string | null;
  readonly locality: string | null;
  readonly country: string | null;
}
