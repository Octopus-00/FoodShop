import { AfterViewInit, Component, computed, ElementRef, inject, ViewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { RouterLink } from '@angular/router';

import { destinationForIdentity } from '../../auth/auth-destination';
import { SessionState } from '../../session/session-state';

@Component({
  selector: 'app-not-found',
  imports: [MatButtonModule, RouterLink],
  templateUrl: './not-found.html',
  styleUrl: './not-found.scss',
})
export class NotFoundPage implements AfterViewInit {
  private readonly session = inject(SessionState);
  @ViewChild('heading', { static: true }) private readonly heading!: ElementRef<HTMLHeadingElement>;

  readonly returnDestination = computed(() => {
    const identity = this.session.identity();
    if (identity !== null) return destinationForIdentity(identity);
    return this.session.status() === 'anonymous' ? '/login' : '/';
  });

  ngAfterViewInit(): void {
    this.heading.nativeElement.focus();
  }
}
