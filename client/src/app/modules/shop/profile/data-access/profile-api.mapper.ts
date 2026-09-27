import { IndividualProfile } from '../models/profile.models';

const PROFILE_KEYS = [
  'customer_number',
  'first_name',
  'last_name',
  'email',
  'phone',
  'address',
  'postal_code',
  'locality',
  'country',
] as const;

export function mapProfile(value: unknown): IndividualProfile {
  // La forme exacte et les bornes sont validées à la frontière HTTP avant d'exposer le profil.
  // Les champs nullables restent absents plutôt que d'inventer des données de remplacement.
  const dto = profileRecord(value);
  return {
    customerNumber: nullableText(dto['customer_number'], 50, 'customer_number'),
    firstName: text(dto['first_name'], 100, 'first_name'),
    lastName: text(dto['last_name'], 100, 'last_name'),
    email: text(dto['email'], 255, 'email'),
    phone: nullableText(dto['phone'], 50, 'phone'),
    address: nullableText(dto['address'], 255, 'address'),
    postalCode: nullableText(dto['postal_code'], 20, 'postal_code'),
    locality: nullableText(dto['locality'], 100, 'locality'),
    country: nullableText(dto['country'], 100, 'country'),
  };
}

function profileRecord(value: unknown): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw new TypeError('profile is invalid');
  }
  const result = value as Record<string, unknown>;
  const keys = Object.keys(result);
  if (keys.length !== PROFILE_KEYS.length || PROFILE_KEYS.some((key) => !(key in result))) {
    throw new TypeError('profile fields are invalid');
  }
  return result;
}

function text(value: unknown, maximum: number, name: string): string {
  if (typeof value !== 'string' || value.length > maximum) {
    throw new TypeError(`${name} is invalid`);
  }
  return value;
}

function nullableText(value: unknown, maximum: number, name: string): string | null {
  if (value === null) return null;
  return text(value, maximum, name);
}
