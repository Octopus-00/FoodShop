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
