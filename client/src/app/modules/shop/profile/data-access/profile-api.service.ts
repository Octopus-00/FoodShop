import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { IndividualProfile } from '../models/profile.models';
import { mapProfile } from './profile-api.mapper';

@Injectable({ providedIn: 'root' })
export class ProfileApiService {
  private readonly http = inject(HttpClient);

  getProfile(): Observable<IndividualProfile> {
    return this.http.get<unknown>('/profile').pipe(map(mapProfile));
  }
}
