import { Component, computed, effect, input, output, signal } from '@angular/core';

import { QuantityTarget } from '../../models/cart.models';
import { parseCartQuantity, unitAcceptsDecimalQuantity } from '../../models/cart-quantity';

@Component({
  selector: 'app-quantity-input',
  templateUrl: './quantity-input.html',
  styleUrl: './quantity-input.scss',
})
export class QuantityInput {
  private static nextId = 0;
  readonly target = input.required<QuantityTarget>();
  readonly quantity = input.required<string>();
  readonly quantityChange = output<string>();
  readonly draftValue = signal('0');
  readonly errorMessage = signal<string | null>(null);
  readonly editing = signal(false);
  readonly errorId = `quantity-error-${QuantityInput.nextId++}`;
  readonly ariaLabel = computed(() => `Quantité pour ${this.target().name}`);
  readonly inputMode = computed(() =>
    unitAcceptsDecimalQuantity(this.target().unit) ? 'decimal' : 'numeric',
  );

  constructor() {
    effect(() => {
      if (!this.editing()) {
        this.draftValue.set(this.quantity());
        this.errorMessage.set(null);
      }
    });
  }

  handleFocus(): void {
    this.editing.set(true);
  }

  handleInput(event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    this.draftValue.set(value);

    if (value === '') {
      this.quantityChange.emit('0');
      this.errorMessage.set(null);
      return;
    }
    const parsed = parseCartQuantity(value, this.target().unit);
    if (parsed !== null) {
      this.quantityChange.emit(parsed.canonical);
      this.errorMessage.set(null);
      return;
    }
    this.errorMessage.set(
      !unitAcceptsDecimalQuantity(this.target().unit) &&
        (value.includes('.') || value.includes(','))
        ? 'Quantité entière requise.'
        : 'Quantité invalide.',
    );
  }

  handleBlur(): void {
    this.editing.set(false);
    this.draftValue.set(this.quantity());
    this.errorMessage.set(null);
  }
}
