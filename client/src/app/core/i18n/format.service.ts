import { inject, Injectable } from '@angular/core';
import { TranslocoService } from '@jsverse/transloco';

import { LocaleService } from './locale.service';

export type ProductUnit = 'KG' | 'G' | 'L' | 'ML' | 'PIECE' | 'BOUTEILLE' | 'COLIS';

const BUSINESS_TIME_ZONE = 'Europe/Zurich';
const DECIMAL_QUANTITY = /^(0|[1-9][0-9]*)(?:\.([0-9]{1,3}))?$/;

@Injectable({ providedIn: 'root' })
export class FormatService {
  private readonly locale = inject(LocaleService);
  private readonly transloco = inject(TranslocoService);

  formatCurrency(cents: number | string | bigint): string {
    const exactCents = integerCents(cents);
    const negative = exactCents < 0n;
    const absolute = negative ? -exactCents : exactCents;
    const whole = absolute / 100n;
    const fraction = (absolute % 100n).toString().padStart(2, '0');
    const formatter = new Intl.NumberFormat(this.locale.activeLocale(), {
      style: 'currency',
      currency: 'CHF',
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    });
    const signedWhole: number | bigint = negative
      ? whole === 0n ? -0 : -whole
      : whole;

    return formatter
      .formatToParts(signedWhole)
      .map((part) => part.type === 'fraction' ? fraction : part.value)
      .join('');
  }

  formatNumber(value: number | bigint, maximumFractionDigits = 3): string {
    if (typeof value === 'number' && !Number.isFinite(value)) {
      throw new TypeError('number is invalid');
    }
    return new Intl.NumberFormat(this.locale.activeLocale(), {
      maximumFractionDigits,
    }).format(value);
  }

  formatDecimal(value: string): string {
    return this.formatExactDecimal(value);
  }

  formatQuantity(value: string, unit: ProductUnit): string {
    const formattedValue = this.formatExactDecimal(value);
    return `${formattedValue} ${this.unitLabel(unit, isExactlyOne(value))}`;
  }

  unitLabel(unit: ProductUnit, singular = true): string {
    switch (unit) {
      case 'KG': return 'kg';
      case 'G': return 'g';
      case 'L': return 'l';
      case 'ML': return 'ml';
      case 'PIECE': return this.translatedUnit('piece', singular);
      case 'BOUTEILLE': return this.translatedUnit('bottle', singular);
      case 'COLIS': return this.translatedUnit('package', singular);
    }
  }

  formatDate(value: string): string {
    const { year, month, day } = civilDateParts(value);
    const instant = new Date(Date.UTC(year, month - 1, day, 12));
    return new Intl.DateTimeFormat(this.locale.activeLocale(), {
      dateStyle: 'medium',
      timeZone: 'UTC',
    }).format(instant);
  }

  formatDateTime(value: Date | string, timeZone = BUSINESS_TIME_ZONE): string {
    const instant = value instanceof Date ? new Date(value.getTime()) : new Date(value);
    if (Number.isNaN(instant.getTime())) {
      throw new TypeError('timestamp is invalid');
    }
    return new Intl.DateTimeFormat(this.locale.activeLocale(), {
      dateStyle: 'medium',
      timeStyle: 'short',
      hourCycle: 'h23',
      timeZone,
    }).format(instant);
  }

  formatPercent(value: number | string): string {
    const rate = typeof value === 'number' ? value : Number(value);
    if (!Number.isFinite(rate)) {
      throw new TypeError('percentage is invalid');
    }
    return new Intl.NumberFormat(this.locale.activeLocale(), {
      style: 'percent',
      minimumFractionDigits: 0,
      maximumFractionDigits: 3,
    }).format(rate / 100);
  }

  private formatExactDecimal(value: string): string {
    const match = DECIMAL_QUANTITY.exec(value);
    if (match === null) {
      throw new TypeError('quantity is invalid');
    }
    const whole = new Intl.NumberFormat(this.locale.activeLocale(), {
      maximumFractionDigits: 0,
    }).format(BigInt(match[1]));
    const fraction = (match[2] ?? '').replace(/0+$/, '');
    if (fraction === '') return whole;
    const decimal = new Intl.NumberFormat(this.locale.activeLocale())
      .formatToParts(1.1)
      .find((part) => part.type === 'decimal')?.value ?? '.';
    return `${whole}${decimal}${fraction}`;
  }

  private translatedUnit(unit: 'piece' | 'bottle' | 'package', singular: boolean): string {
    // La langue Transloco et activeLocale sont activées atomiquement par LocaleService.
    this.locale.activeLocale();
    return this.transloco.translate(`format.unit.${unit}.${singular ? 'one' : 'other'}`);
  }
}

function integerCents(value: number | string | bigint): bigint {
  if (typeof value === 'bigint') return value;
  if (typeof value === 'number') {
    if (!Number.isSafeInteger(value)) throw new TypeError('cents are invalid');
    return BigInt(value);
  }
  if (!/^-?(0|[1-9][0-9]*)$/.test(value)) throw new TypeError('cents are invalid');
  return BigInt(value);
}

function isExactlyOne(value: string): boolean {
  const match = DECIMAL_QUANTITY.exec(value);
  if (match === null) throw new TypeError('quantity is invalid');
  return match[1] === '1' && (match[2] ?? '').replace(/0/g, '') === '';
}

function civilDateParts(value: string): { year: number; month: number; day: number } {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (match === null) throw new TypeError('civil date is invalid');
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  if (year < 1 || month < 1 || month > 12 || day < 1 || day > days[month - 1]) {
    throw new TypeError('civil date is invalid');
  }
  return { year, month, day };
}
