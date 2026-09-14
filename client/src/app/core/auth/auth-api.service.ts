import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { authIdentityFromDto, forgotPasswordMessageFromDto } from './auth-api.mapper';
import {
  ForgotPasswordRequestDto,
  LoginRequestDto,
  LoginResponseDto,
  MeResponseDto,
  ResetPasswordRequestDto,
  SetPasswordRequestDto,
} from './auth-api.models';
import { AuthIdentity } from './auth.models';

@Injectable({ providedIn: 'root' })
export class AuthApiService {
  private readonly http = inject(HttpClient);

  login(request: LoginRequestDto): Observable<AuthIdentity> {
    return this.http
      .post<LoginResponseDto>('/auth/login', request)
      .pipe(map(({ user }) => authIdentityFromDto(user)));
  }

  me(): Observable<AuthIdentity> {
    return this.http
      .get<MeResponseDto>('/auth/me')
      .pipe(map(({ user }) => authIdentityFromDto(user)));
  }

  logout(): Observable<void> {
    return this.http.post<void>('/auth/logout', null);
  }

  forgotPassword(request: ForgotPasswordRequestDto): Observable<string> {
    return this.http
      .post<unknown>('/auth/forgot-password', request)
      .pipe(map(forgotPasswordMessageFromDto));
  }

  setPassword(request: SetPasswordRequestDto): Observable<void> {
    return this.http.post<void>('/auth/set-password', request);
  }

  resetPassword(request: ResetPasswordRequestDto): Observable<void> {
    return this.http.post<void>('/auth/reset-password', request);
  }
}
