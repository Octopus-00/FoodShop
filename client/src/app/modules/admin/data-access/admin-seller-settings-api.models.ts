// Paramètres globaux du vendeur : ils ne décrivent ni une Company cliente ni son planning Shop.
export interface SellerSettingsDto {
  legal_name: string;
  address: string;
  postal_code: string;
  locality: string;
  country: string;
  uid: string | null;
  vat_number: string | null;
  email: string;
  phone: string;
  has_logo: boolean;
  logo_url: string | null;
  updated_at: string;
}

export interface SellerSettings {
  legalName: string;
  address: string;
  postalCode: string;
  locality: string;
  country: string;
  uid: string | null;
  vatNumber: string | null;
  email: string;
  phone: string;
  hasLogo: boolean;
  logoUrl: string | null;
  updatedAt: string;
}

export interface UpdateSellerSettingsRequest {
  legal_name: string;
  address: string;
  postal_code: string;
  locality: string;
  country: string;
  uid: string | null;
  vat_number: string | null;
  email: string;
  phone: string;
  expected_updated_at: string;
}
