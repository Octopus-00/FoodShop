import { Component, computed, inject, signal } from '@angular/core';
import { MatMenuModule } from '@angular/material/menu';
import { TranslocoPipe } from '@jsverse/transloco';

import { LocaleService } from '../../core/i18n/locale.service';
import { SupportedLanguage, SwissLocale } from '../../core/i18n/supported-languages';

interface LanguageOption {
  readonly code: SupportedLanguage;
  readonly shortName: string;
  readonly accessibleName: string;
  readonly locale: SwissLocale;
}

@Component({
  selector: 'app-language-switcher',
  imports: [MatMenuModule, TranslocoPipe],
  templateUrl: './language-switcher.html',
  styleUrl: './language-switcher.scss',
})
export class LanguageSwitcher {
  private readonly locale = inject(LocaleService);

  readonly activeLanguage = this.locale.activeLanguage;
  readonly pendingLanguage = signal<SupportedLanguage | null>(null);
  readonly changeFailed = signal(false);
  readonly options: readonly LanguageOption[] = [
    { code: 'fr', shortName: 'FR', accessibleName: 'Français', locale: 'fr-CH' },
    { code: 'de', shortName: 'DE', accessibleName: 'Deutsch', locale: 'de-CH' },
    { code: 'it', shortName: 'IT', accessibleName: 'Italiano', locale: 'it-CH' },
    { code: 'en', shortName: 'EN', accessibleName: 'English', locale: 'en-CH' },
  ];
  readonly activeOption = computed(
    () => this.options.find((option) => option.code === this.activeLanguage()) ?? this.options[0],
  );

  async selectLanguage(language: SupportedLanguage): Promise<void> {
    if (language === this.activeLanguage() || this.pendingLanguage() !== null) {
      return;
    }

    this.pendingLanguage.set(language);
    this.changeFailed.set(false);
    try {
      await this.locale.setLanguage(language);
      this.changeFailed.set(this.activeLanguage() !== language);
    } catch {
      this.changeFailed.set(true);
    } finally {
      this.pendingLanguage.set(null);
    }
  }
}
