import { Component, computed, inject, NgZone, OnDestroy, OnInit, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { LocaleService } from '../../../../core/i18n/locale.service';
import { localizedPublicUrl } from '../../../../core/i18n/localized-public-routing';

const zurichClock = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'Europe/Zurich',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hourCycle: 'h23',
});

/** Remaining civil clock time until the next midnight in Europe/Zurich. */
export function countdownToZurichMidnight(now: Date): string {
  const parts = zurichClock.formatToParts(now);
  const part = (type: string): number => Number(parts.find((item) => item.type === type)?.value);
  const seconds = 86_400 - part('hour') * 3_600 - part('minute') * 60 - part('second');
  const hours = Math.floor(seconds / 3_600);
  const minutes = Math.floor((seconds % 3_600) / 60);
  const remainingSeconds = seconds % 60;
  return [hours, minutes, remainingSeconds].map((value) => String(value).padStart(2, '0')).join(':');
}

@Component({
  selector: 'app-home',
  imports: [RouterLink],
  templateUrl: './home.html',
  styleUrl: './home.scss',
})
export class HomePage implements OnInit, OnDestroy {
  private readonly zone = inject(NgZone);
  private readonly locale = inject(LocaleService);
  readonly countdown = signal(countdownToZurichMidnight(new Date()));
  readonly contactLink = computed(() =>
    localizedPublicUrl(this.locale.activeLanguage(), 'contact'),
  );
  readonly universes = [
    { name: 'Épicerie', icon: 'grocery.svg' },
    { name: 'Fruits + légumes', icon: 'produce.svg' },
    { name: 'Boissons', icon: 'drinks.svg' },
    { name: 'Produits laitiers', icon: 'dairy.svg' },
    { name: 'Boucherie', icon: 'butcher.svg' },
    { name: 'Entretien', icon: 'cleaning.svg' },
  ] as const;

  private timer: ReturnType<typeof setInterval> | null = null;

  // Le timer tourne hors Angular ; seule la mise à jour visible du signal réentre dans la zone.
  ngOnInit(): void {
    this.zone.runOutsideAngular(() => {
      this.timer = setInterval(() => {
        this.zone.run(() => this.countdown.set(countdownToZurichMidnight(new Date())));
      }, 1_000);
    });
  }

  ngOnDestroy(): void {
    if (this.timer !== null) clearInterval(this.timer);
  }
}
