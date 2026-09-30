import { TestBed } from '@angular/core/testing';
import { provideTransloco } from '@jsverse/transloco';

import { FormatService } from './format.service';
import { LOCALE_LOCAL_STORAGE, LOCALE_NAVIGATOR, LocaleService } from './locale.service';
import { FoodShopTranslocoLoader } from './transloco-loader';
import { foodshopTranslocoConfig } from './transloco.config';
import { SupportedLanguage } from './supported-languages';

describe('FormatService', () => {
  let format: FormatService;
  let locale: LocaleService;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LOCALE_LOCAL_STORAGE, useValue: null },
        { provide: LOCALE_NAVIGATOR, useValue: { languages: ['fr-CH'], language: 'fr-CH' } },
      ],
    });
    format = TestBed.inject(FormatService);
    locale = TestBed.inject(LocaleService);
  });

  it('uses the Swiss Intl currency conventions while keeping integer cents exact', async () => {
    const expected = {
      fr: ['0.00 CHF', '0.01 CHF', '1.05 CHF', '12.50 CHF', '1 234.50 CHF'],
      de: ['CHF 0.00', 'CHF 0.01', 'CHF 1.05', 'CHF 12.50', "CHF 1'234.50"],
      it: ['CHF 0.00', 'CHF 0.01', 'CHF 1.05', 'CHF 12.50', 'CHF 1234.50'],
      en: ['CHF 0.00', 'CHF 0.01', 'CHF 1.05', 'CHF 12.50', "CHF 1'234.50"],
    } as const;
    for (const language of languages()) {
      await locale.setLanguage(language);
      expect([0, 1, 105, 1250, 123450].map((cents) => format.formatCurrency(cents)))
        .withContext(language).toEqual(expected[language]);
    }
    expect(format.formatCurrency('900719925474099312345')).toContain("9'007'199'254'740'993'123.45");
  });

  it('localizes decimal and thousands separators without parsing formatted output', async () => {
    const expected = { fr: '1 234,5', de: "1'234.5", it: '1234.5', en: "1'234.5" } as const;
    for (const language of languages()) {
      await locale.setLanguage(language);
      expect(format.formatNumber(1234.5)).withContext(language).toBe(expected[language]);
    }
  });

  it('formats exact quantities and localized singular or plural unit labels', async () => {
    const expected = {
      fr: ['1 pièce', '2 pièces', '5 pièces', '1 bouteille', '2 bouteilles', '1 colis', '2 colis', '1,5 kg', '250 g', '1,25 l', '500 ml'],
      de: ['1 Stück', '2 Stück', '5 Stück', '1 Flasche', '2 Flaschen', '1 Paket', '2 Pakete', '1.5 kg', '250 g', '1.25 l', '500 ml'],
      it: ['1 pezzo', '2 pezzi', '5 pezzi', '1 bottiglia', '2 bottiglie', '1 collo', '2 colli', '1.5 kg', '250 g', '1.25 l', '500 ml'],
      en: ['1 piece', '2 pieces', '5 pieces', '1 bottle', '2 bottles', '1 package', '2 packages', '1.5 kg', '250 g', '1.25 l', '500 ml'],
    } as const;
    const values = [
      ['1', 'PIECE'], ['2', 'PIECE'], ['5.000', 'PIECE'],
      ['1', 'BOUTEILLE'], ['2', 'BOUTEILLE'], ['1', 'COLIS'], ['2', 'COLIS'],
      ['1.500', 'KG'], ['250.000', 'G'], ['1.250', 'L'], ['500.000', 'ML'],
    ] as const;
    for (const language of languages()) {
      await locale.setLanguage(language);
      expect(values.map(([value, unit]) => format.formatQuantity(value, unit)))
        .withContext(language).toEqual(expected[language]);
    }
  });

  it('formats an exact decimal without appending a unit', async () => {
    await locale.setLanguage('fr');
    expect(format.formatDecimal('9007199254740993.125')).toBe('9 007 199 254 740 993,125');
    await locale.setLanguage('en');
    expect(format.formatDecimal('9007199254740993.125')).toBe("9'007'199'254'740'993.125");
  });

  it('formats civil dates without allowing a timezone to change the calendar day', async () => {
    const expected = {
      fr: '1 oct. 2026', de: '01.10.2026', it: '1 ott 2026', en: '1 Oct 2026',
    } as const;
    for (const language of languages()) {
      await locale.setLanguage(language);
      expect(format.formatDate('2026-10-01')).withContext(language).toBe(expected[language]);
    }
    for (const invalid of ['2026-02-29', '2026-13-01', '2026-01-32', '01.10.2026']) {
      expect(() => format.formatDate(invalid)).toThrowError(TypeError);
    }
  });

  it('keeps timestamp instants and applies the explicit Europe/Zurich timezone', async () => {
    const expected = {
      fr: '1 oct. 2026, 12:30', de: '01.10.2026, 12:30',
      it: '1 ott 2026, 12:30', en: '1 Oct 2026, 12:30',
    } as const;
    const instant = new Date('2026-10-01T10:30:00Z');
    for (const language of languages()) {
      await locale.setLanguage(language);
      expect(format.formatDateTime(instant)).withContext(language).toBe(expected[language]);
      expect(instant.toISOString()).toBe('2026-10-01T10:30:00.000Z');
    }
  });

  it('localizes percentage presentation without changing the business rate', async () => {
    const expected = {
      fr: ['2,6%', '8,1%'], de: ['2.6%', '8.1%'], it: ['2.6%', '8.1%'], en: ['2.6%', '8.1%'],
    } as const;
    for (const language of languages()) {
      await locale.setLanguage(language);
      expect(['2.6', '8.1'].map((rate) => format.formatPercent(rate)))
        .withContext(language).toEqual(expected[language]);
    }
  });

  it('rejects malformed presentation inputs', () => {
    expect(() => format.formatCurrency(1.2)).toThrowError(TypeError);
    expect(() => format.formatCurrency('01')).toThrowError(TypeError);
    expect(() => format.formatNumber(Number.NaN)).toThrowError(TypeError);
    expect(() => format.formatQuantity('1.2345', 'KG')).toThrowError(TypeError);
    expect(() => format.formatDecimal('1.2345')).toThrowError(TypeError);
    expect(() => format.formatDateTime('not-a-date')).toThrowError(TypeError);
    expect(() => format.formatPercent('not-a-rate')).toThrowError(TypeError);
  });
});

function languages(): readonly SupportedLanguage[] {
  return ['fr', 'de', 'it', 'en'];
}
