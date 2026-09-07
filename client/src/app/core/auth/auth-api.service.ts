import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { authIdentityFromDto } from './auth-api.mapper';
import { LoginRequestDto, LoginResponseDto, MeResponseDto } from './auth-api.models';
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
}
