import { afterNextRender, Component, computed, inject, NgZone, OnDestroy, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';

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
  imports: [RouterLink, TranslocoPipe],
  templateUrl: './home.html',
  styleUrl: './home.scss',
})
export class HomePage implements OnDestroy {
  private readonly zone = inject(NgZone);
  private readonly locale = inject(LocaleService);
  readonly countdown = signal('--:--:--');
  readonly contactLink = computed(() =>
    localizedPublicUrl(this.locale.activeLanguage(), 'contact'),
  );
  readonly universes = [
    { key: 'home.universes.grocery', icon: 'grocery.svg' },
    { key: 'home.universes.produce', icon: 'produce.svg' },
    { key: 'home.universes.drinks', icon: 'drinks.svg' },
    { key: 'home.universes.dairy', icon: 'dairy.svg' },
    { key: 'home.universes.butcher', icon: 'butcher.svg' },
    { key: 'home.universes.cleaning', icon: 'cleaning.svg' },
  ] as const;

  private timer: ReturnType<typeof setInterval> | null = null;

  constructor() {
    // afterNextRender n'est exécuté que dans le navigateur. Le serveur et le premier rendu
    // client partagent ainsi la valeur stable avant que l'horloge vivante ne démarre.
    afterNextRender(() => {
      this.countdown.set(countdownToZurichMidnight(new Date()));
      this.zone.runOutsideAngular(() => {
        this.timer = setInterval(() => {
          this.zone.run(() => this.countdown.set(countdownToZurichMidnight(new Date())));
        }, 1_000);
      });
    });
  }

  ngOnDestroy(): void {
    if (this.timer !== null) clearInterval(this.timer);
  }
}
