import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';
import { provideTransloco, TranslocoService, Translation } from '@jsverse/transloco';

import { SUPPORTED_LANGUAGES, SupportedLanguage } from './supported-languages';
import { foodshopTranslocoConfig } from './transloco.config';
import { FoodShopTranslocoLoader } from './transloco-loader';

describe('FoodShopTranslocoLoader', () => {
  it('loads a complete minimal dictionary for every supported language', async () => {
    const loader = new FoodShopTranslocoLoader();
    const expected: Record<SupportedLanguage, string> = {
      fr: 'Socle multilingue actif.',
      de: 'Mehrsprachige Grundlage aktiv.',
      it: 'Base multilingue attiva.',
      en: 'Multilingual foundation active.',
    };

    for (const language of SUPPORTED_LANGUAGES) {
      const value = await loader.getTranslation(language);
      expect(readCommonTest(value)).toBe(expected[language]);
      expect(readLanguageKeys(value)).toEqual([
        'changeFailed',
        'changingLabel',
        'de',
        'en',
        'fr',
        'it',
        'selectorLabel',
      ]);
    }
  });

  it('keeps every dictionary structurally identical and every leaf non-empty', async () => {
    const loader = new FoodShopTranslocoLoader();
    const dictionaries = await Promise.all(
      SUPPORTED_LANGUAGES.map(async (language) => [language, await loader.getTranslation(language)] as const),
    );
    const dictionaryByLanguage = new Map(dictionaries);
    const referenceKeys = flattenedKeys(dictionaries[0][1]);

    for (const [language, dictionary] of dictionaries) {
      const keys = flattenedKeys(dictionary);
      expect(keys).withContext(language).toEqual(referenceKeys);
      for (const key of keys) {
        expect(readLeaf(dictionary, key).trim()).withContext(`${language}:${key}`).not.toBe('');
      }
    }
    expect(referenceKeys.filter((key) => key.startsWith('auth.'))).toHaveSize(36);
    expect(referenceKeys.filter((key) => key.startsWith('format.unit.'))).toHaveSize(6);
    expect(referenceKeys.filter((key) => key.startsWith('shop.catalog.'))).toHaveSize(47);
    expect(referenceKeys.filter((key) => key.startsWith('shop.common.'))).toHaveSize(6);
    expect(referenceKeys.filter((key) => key.startsWith('shop.shell.'))).toHaveSize(34);
    expect(referenceKeys.filter((key) => key.startsWith('shop.cart.'))).toHaveSize(39);
    expect(referenceKeys.filter((key) => key.startsWith('shop.checkout.'))).toHaveSize(7);
    expect(referenceKeys.filter((key) => key.startsWith('shop.orders.'))).toHaveSize(71);
    expect(referenceKeys.filter((key) => key.startsWith('shop.invoice.'))).toHaveSize(28);
    expect(referenceKeys.filter((key) => key.startsWith('shop.profile.'))).toHaveSize(16);
    expect(referenceKeys.filter((key) => key.startsWith('shop.catalogGate.'))).toHaveSize(9);
    expect(referenceKeys.filter((key) => key.startsWith('notFound.'))).toHaveSize(3);
    expect(referenceKeys.filter((key) => key.startsWith('shared.mascot.'))).toHaveSize(1);
    expect(readLeaf(dictionaryByLanguage.get('de')!, 'shop.catalog.count.other')).toBe('Produkte');
    expect(
      readLeaf(dictionaryByLanguage.get('en')!, 'shop.catalog.promotion.packageAbbreviation'),
    ).toBe('pkg.');
    expect(readLeaf(dictionaryByLanguage.get('it')!, 'shop.cart.summary.checkout')).toBe(
      "Effettua l'ordine",
    );
    expect(readLeaf(dictionaryByLanguage.get('it')!, 'shop.cart.errors.generic')).toBe(
      'Impossibile effettuare l’ordine. Riprovate.',
    );
    expect(readLeaf(dictionaryByLanguage.get('de')!, 'shop.cart.summary.note')).toBe(
      'Der endgültige Betrag wird bei der Bestellbestätigung neu berechnet.',
    );
    expect(readLeaf(dictionaryByLanguage.get('fr')!, 'shop.orders.payment.mode.delivery')).toBe('À la livraison');
    expect(readLeaf(dictionaryByLanguage.get('de')!, 'shop.orders.payment.mode.delivery')).toBe('Bei Lieferung');
    expect(readLeaf(dictionaryByLanguage.get('it')!, 'shop.orders.payment.mode.delivery')).toBe('Alla consegna');
    expect(readLeaf(dictionaryByLanguage.get('en')!, 'shop.orders.payment.mode.delivery')).toBe('On delivery');
    expect(
      readLeaf(dictionaryByLanguage.get('de')!, 'shop.orders.detail.totalWeightNotApplicable'),
    ).toBe('Gesamtgewicht nicht zutreffend');
    expect(readLeaf(dictionaryByLanguage.get('de')!, 'shop.orders.detail.weightNotApplicable')).toBe(
      'Gewicht nicht zutreffend',
    );
    expect(readLeaf(dictionaryByLanguage.get('fr')!, 'shop.invoice.title')).toBe('FACTURE');
    expect(readLeaf(dictionaryByLanguage.get('de')!, 'shop.invoice.billingTitle')).toBe(
      'RECHNUNGSADRESSE',
    );
    expect(readLeaf(dictionaryByLanguage.get('it')!, 'shop.invoice.pdf.download')).toBe(
      'Scarica il PDF',
    );
    expect(readLeaf(dictionaryByLanguage.get('en')!, 'shop.invoice.totals.amountDue')).toBe(
      'Amount due',
    );
    expect(readLeaf(dictionaryByLanguage.get('fr')!, 'shop.profile.title')).toBe('Mon profil');
    expect(readLeaf(dictionaryByLanguage.get('de')!, 'shop.profile.section.personal')).toBe(
      'Persönliche Angaben',
    );
    expect(readLeaf(dictionaryByLanguage.get('it')!, 'shop.profile.field.postalCode')).toBe('NPA');
    expect(readLeaf(dictionaryByLanguage.get('en')!, 'shop.profile.notProvided')).toBe(
      'Not provided',
    );
    expect(readLeaf(dictionaryByLanguage.get('de')!, 'shop.catalogGate.error.title')).toBe(
      'Shop nicht verfügbar',
    );
    expect(readLeaf(dictionaryByLanguage.get('it')!, 'notFound.title')).toBe(
      'Pagina non trovata',
    );
    expect(readLeaf(dictionaryByLanguage.get('en')!, 'shared.mascot.waveAria')).toBe(
      'Make the FoodShop mascot wave',
    );
  });

  it('provides the final Auth vocabulary in French, German, Italian and English', async () => {
    const loader = new FoodShopTranslocoLoader();
    const expected = {
      fr: ['Connexion à votre espace', 'Mot de passe oublié', 'Définir votre mot de passe', 'Réinitialiser votre mot de passe'],
      de: ['Bei Ihrem Konto anmelden', 'Passwort vergessen', 'Passwort festlegen', 'Passwort zurücksetzen'],
      it: ['Accedi al vostro account', 'Password dimenticata', 'Imposta la password', 'Reimposta la password'],
      en: ['Sign in to your account', 'Forgot your password?', 'Set your password', 'Reset your password'],
    } as const;

    for (const language of SUPPORTED_LANGUAGES) {
      const dictionary = await loader.getTranslation(language);
      expect([
        readLeaf(dictionary, 'auth.login.title'),
        readLeaf(dictionary, 'auth.forgotPassword.title'),
        readLeaf(dictionary, 'auth.password.setTitle'),
        readLeaf(dictionary, 'auth.password.resetTitle'),
      ]).withContext(language).toEqual(expected[language]);
    }
  });

  it('rejects an unsupported language', async () => {
    await expectAsync(new FoodShopTranslocoLoader().getTranslation('es')).toBeRejectedWithError(
      TypeError,
      'Unsupported FoodShop language: es',
    );
  });

  it('loads translations through build imports without making an HTTP or /api request', async () => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideTransloco({
          config: foodshopTranslocoConfig(),
          loader: FoodShopTranslocoLoader,
        }),
      ],
    });
    const service = TestBed.inject(TranslocoService);
    const http = TestBed.inject(HttpTestingController);

    expect(readCommonTest(await firstValueFrom(service.load('fr')))).toBe(
      'Socle multilingue actif.',
    );
    http.expectNone((request) => request.url.startsWith('/api'));
    http.verify();
  });
});

function readCommonTest(value: Translation): string {
  return (value['common'] as Translation)['test'] as string;
}

function readLanguageKeys(value: Translation): string[] {
  const common = value['common'] as Translation;
  return Object.keys(common['language'] as Translation).sort();
}

function flattenedKeys(value: Translation, prefix = ''): string[] {
  return Object.entries(value)
    .flatMap(([key, entry]) => {
      const path = prefix ? `${prefix}.${key}` : key;
      return typeof entry === 'string' ? [path] : flattenedKeys(entry as Translation, path);
    })
    .sort();
}

function readLeaf(value: Translation, path: string): string {
  return path.split('.').reduce<Translation | string>((entry, key) => {
    return (entry as Translation)[key] as Translation | string;
  }, value) as string;
}
