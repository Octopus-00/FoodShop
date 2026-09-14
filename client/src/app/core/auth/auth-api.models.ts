import { ApiId, CustomerType, UserRole } from './auth.models';

export interface LoginRequestDto {
  readonly email: string;
  readonly password: string;
}

export interface ForgotPasswordRequestDto {
  readonly email: string;
}

export interface ForgotPasswordResponseDto {
  readonly message: string;
}

export interface SetPasswordRequestDto {
  readonly token: string;
  readonly password: string;
}

export type ResetPasswordRequestDto = SetPasswordRequestDto;

export interface AuthIdentityDto {
  readonly id: ApiId;
  readonly email: string;
  readonly role: UserRole;
  readonly customer_type: CustomerType;
}

export interface LoginUserDto extends AuthIdentityDto {
  readonly first_name: string;
  readonly last_name: string;
}

export interface LoginResponseDto {
  readonly user: LoginUserDto;
}

export interface MeResponseDto {
  readonly user: AuthIdentityDto;
}
