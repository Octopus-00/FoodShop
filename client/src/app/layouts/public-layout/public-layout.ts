import { Component, computed, inject } from '@angular/core';
import { RouterLink, RouterOutlet } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';

import { LocaleService } from '../../core/i18n/locale.service';
import { localizedPublicUrl } from '../../core/i18n/localized-public-routing';
import { LanguageSwitcher } from '../../shared/language-switcher/language-switcher';

@Component({
  selector: 'app-public-layout',
  imports: [LanguageSwitcher, RouterLink, RouterOutlet, TranslocoPipe],
  templateUrl: './public-layout.html',
  styleUrl: './public-layout.scss',
})
export class PublicLayout {
  private readonly locale = inject(LocaleService);

  readonly homeLink = computed(() => localizedPublicUrl(this.locale.activeLanguage(), 'home'));
  readonly contactLink = computed(() =>
    localizedPublicUrl(this.locale.activeLanguage(), 'contact'),
  );
}
