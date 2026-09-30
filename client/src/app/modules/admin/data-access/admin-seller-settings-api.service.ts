import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { SellerSettings, SellerSettingsDto, UpdateSellerSettingsRequest } from './admin-seller-settings-api.models';
import { apiUrl } from '../../../core/http/api-url';

@Injectable({ providedIn: 'root' })
/** Charge et sauvegarde l'identité globale du vendeur, avec un flux binaire séparé pour le logo. */
export class AdminSellerSettingsApiService {
  private readonly http = inject(HttpClient);

  get(): Observable<SellerSettings> {
    return this.http.get<SellerSettingsDto>('/admin/settings/seller').pipe(map(mapSettings));
  }

  update(body: UpdateSellerSettingsRequest): Observable<SellerSettings> {
    return this.http.put<SellerSettingsDto>('/admin/settings/seller', body).pipe(map(mapSettings));
  }

  uploadLogo(file: File): Observable<SellerSettings> {
    const body = new FormData();
    body.append('file', file);
    return this.http.put<SellerSettingsDto>('/admin/settings/seller/logo', body).pipe(map(mapSettings));
  }

  deleteLogo(): Observable<void> {
    return this.http.delete<void>('/admin/settings/seller/logo');
  }

  logoURL(settings: SellerSettings): string | null {
    return settings.logoUrl ? `${apiUrl(settings.logoUrl)}?v=${encodeURIComponent(settings.updatedAt)}` : null;
  }
}

// La conversion conserve les valeurs serveur et ajoute seulement la forme utilisée par le formulaire.
export function mapSettings(dto: SellerSettingsDto): SellerSettings {
  return {
    legalName: dto.legal_name,
    address: dto.address,
    postalCode: dto.postal_code,
    locality: dto.locality,
    country: dto.country,
    uid: dto.uid,
    vatNumber: dto.vat_number,
    email: dto.email,
    phone: dto.phone,
    hasLogo: dto.has_logo,
    logoUrl: dto.logo_url === null ? null : apiUrl(dto.logo_url),
    updatedAt: dto.updated_at,
  };
}
