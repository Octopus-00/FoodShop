import { AuthIdentityDto } from './auth-api.models';
import { AuthIdentity } from './auth.models';

export function authIdentityFromDto(dto: AuthIdentityDto): AuthIdentity {
  return {
    userId: dto.id,
    email: dto.email,
    role: dto.role,
    customerType: dto.customer_type,
  };
}

export function forgotPasswordMessageFromDto(value: unknown): string {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw new Error('Invalid forgot password response');
  }
  const response = value as Record<string, unknown>;
  if (Object.keys(response).length !== 1 || typeof response['message'] !== 'string') {
    throw new Error('Invalid forgot password response');
  }
  return response['message'];
}
