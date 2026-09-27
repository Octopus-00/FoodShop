import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { CdkTrapFocus } from '@angular/cdk/a11y';
import { Component, ElementRef, inject, OnInit, signal, ViewChild } from '@angular/core';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, RouterLink } from '@angular/router';

import { adminPaymentLabel, adminStatusLabel, formatAdminCashRounding, formatAdminCHF } from '../../shared/admin-formatters';
import {
  AdminOrderDetail,
  AdminOrderEvent,
  AdminOrderEventType,
  AdminOrderItemDto,
} from '../../data-access/admin-order-detail-api.models';
import { AdminOrdersApiService } from '../../data-access/admin-orders-api.service';
import { AdminInvoice } from '../../data-access/admin-invoices-api.models';
import { AdminInvoicesApiService } from '../../data-access/admin-invoices-api.service';
import { AdminProductsApiService } from '../../data-access/admin-products-api.service';
import { AdminProductOption } from '../../data-access/admin-products-api.models';
import { AdminPackagingTypesApiService } from '../../data-access/admin-packaging-types-api.service';
import { AdminPackagingType } from '../../data-access/admin-packaging-types-api.models';
import { compactProductQuantity } from '../../shared/product-quantity-display';
import { formatCivilDate } from '../../../../shared/civil-date';
import { adminOrdersQueryParams, readAdminOrdersState } from '../orders/admin-orders-state';

interface PackagingEntry {
  readonly type: AdminPackagingType;
  readonly delivered: string;
  readonly returned: string;
}

type EditDialog = 'add' | 'update' | 'remove' | null;

@Component({
  selector: 'app-admin-order-detail',
  imports: [CdkTrapFocus, DatePipe, MatButtonModule, ReactiveFormsModule, RouterLink],
  templateUrl: './admin-order-detail.html',
  styleUrl: './admin-order-detail.scss',
})
/** Orchestre le snapshot historique, le workflow Order, la facture et les mutations de lignes. */
export class AdminOrderDetailPage implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly api = inject(AdminOrdersApiService);
  private readonly invoicesApi = inject(AdminInvoicesApiService);
  private readonly productsApi = inject(AdminProductsApiService);
  private readonly packagingApi = inject(AdminPackagingTypesApiService);
  private readonly id = this.route.snapshot.paramMap.get('id') ?? '';
  readonly returnQueryParams = adminOrdersQueryParams(readAdminOrdersState(this.route.snapshot.queryParamMap));
  private focusOrigin: HTMLElement | null = null;
  private paymentFocusOrigin: HTMLElement | null = null;
  private preparationFocusOrigin: HTMLElement | null = null;
  private deliveryFocusOrigin: HTMLElement | null = null;
  private deliveredFocusOrigin: HTMLElement | null = null;
  private cancellationFocusOrigin: HTMLElement | null = null;
  @ViewChild('orderTitle') private orderTitle?: ElementRef<HTMLElement>;

  readonly order = signal<AdminOrderDetail | null>(null);
  readonly invoice = signal<AdminInvoice | null>(null);
  readonly loading = signal(true);
  readonly notFound = signal(false);
  readonly error = signal(false);
  readonly confirmingValidation = signal(false);
  readonly validating = signal(false);
  readonly validationMessage = signal('');
  readonly validationError = signal('');
  readonly confirmingPayment = signal(false);
  readonly markingPaid = signal(false);
  readonly paymentMessage = signal('');
  readonly paymentError = signal('');
  readonly confirmingPreparation = signal(false);
  readonly startingPreparation = signal(false);
  readonly preparationMessage = signal('');
  readonly preparationError = signal('');
  readonly confirmingDelivery = signal(false);
  readonly startingDelivery = signal(false);
  readonly deliveryMessage = signal('');
  readonly deliveryError = signal('');
  readonly confirmingDelivered = signal(false);
  readonly markingDelivered = signal(false);
  readonly deliveredMessage = signal('');
  readonly deliveredError = signal('');
  readonly loadingPackaging = signal(false);
  readonly packagingLoaded = signal(false);
  readonly packagingEntries = signal<readonly PackagingEntry[]>([]);
  readonly confirmingCancellation = signal(false);
  readonly cancelling = signal(false);
  readonly cancellationMessage = signal('');
  readonly cancellationError = signal('');
  readonly dialog = signal<EditDialog>(null);
  readonly selectedItem = signal<AdminOrderItemDto | null>(null);
  readonly productOptions = signal<AdminProductOption[]>([]);
  readonly selectedProduct = signal<AdminProductOption | null>(null);
  readonly searchingProducts = signal(false);
  readonly editing = signal(false);
  readonly editError = signal('');
  readonly editPageError = signal('');
  readonly editMessage = signal('');
  readonly productSearch = new FormControl('', { nonNullable: true });
  readonly quantity = new FormControl('', { nonNullable: true });
  readonly formatCHF = formatAdminCHF;
  readonly formatCashRounding = formatAdminCashRounding;
  readonly civilDate = formatCivilDate;
  readonly formatQuantity = compactProductQuantity;
  readonly statusLabel = adminStatusLabel;

  ngOnInit(): void {
    this.load();
  }
  retry(): void {
    if (!this.loading()) this.load();
  }

  requestValidation(): void {
    if (this.validating() || this.order()?.status !== 'PENDING') return;
    this.confirmingValidation.set(true);
    this.validationError.set('');
  }
  cancelValidation(): void {
    if (!this.validating()) this.confirmingValidation.set(false);
  }
  confirmValidation(): void {
    if (this.validating() || !this.confirmingValidation() || this.order()?.status !== 'PENDING')
      return;
    this.validating.set(true);
    this.validationError.set('');
    this.api.validateOrder(this.id).subscribe({
      next: () => {
        this.confirmingValidation.set(false);
        this.validating.set(false);
        this.validationMessage.set('Commande validée.');
        this.load();
      },
      error: (failure: unknown) => {
        this.confirmingValidation.set(false);
        this.validating.set(false);
        const code = this.publicErrorCode(failure);
        if (code === 'insufficient_stock')
          this.validationError.set('Stock insuffisant pour valider cette commande.');
        else if (code === 'minimum_order_amount')
          this.validationError.set('Le minimum de CHF 40 HT n’est pas atteint.');
        else if (code === 'product_unavailable')
          this.validationError.set('Un produit de la commande n’est plus disponible.');
        else if (code === 'invalid_transition') {
          this.validationError.set('Cette commande a déjà été traitée.');
          this.load();
        } else this.validationError.set('Impossible de valider la commande. Réessayez.');
      },
    });
  }

  canMarkPaid(): boolean {
    const order = this.order();
    return (
      order !== null &&
      this.invoice() !== null &&
      order.paymentStatus === 'PENDING' &&
      ['VALIDATED', 'PREPARATION', 'DELIVERY', 'DELIVERED'].includes(order.status)
    );
  }
  requestPayment(event: Event): void {
    if (this.markingPaid() || !this.canMarkPaid()) return;
    this.paymentFocusOrigin = event.currentTarget as HTMLElement;
    this.paymentError.set('');
    this.paymentMessage.set('');
    this.confirmingPayment.set(true);
  }
  cancelPayment(): void {
    if (!this.markingPaid()) this.closePaymentAndRestoreFocus();
  }
  closePaymentOnEscape(event: Event): void {
    if (!this.markingPaid()) {
      event.preventDefault();
      this.closePaymentAndRestoreFocus();
    }
  }
  // L'interface propose une transition compatible avec l'état connu ; le backend la revalide avec sa version courante.
  confirmPayment(): void {
    const order = this.order();
    if (this.markingPaid() || !this.confirmingPayment() || !order || !this.canMarkPaid()) return;
    this.markingPaid.set(true);
    this.paymentError.set('');
    this.api.markPaid(order.id, order.updatedAt).subscribe({
      next: () => {
        this.markingPaid.set(false);
        this.paymentMessage.set('Paiement enregistré.');
        this.closePaymentAndRestoreFocus();
        this.load();
      },
      error: (failure: unknown) => {
        this.markingPaid.set(false);
        const code = this.publicErrorCode(failure);
        if (code === 'already_paid') {
          this.paymentError.set('Cette commande est déjà marquée comme payée.');
          this.closePaymentAndRestoreFocus();
          this.load();
        } else if (code === 'stale_order') {
          this.paymentError.set('Cette commande a été modifiée entre-temps.');
          this.closePaymentAndRestoreFocus();
          this.load();
        } else if (code === 'invoice_required') {
          this.paymentError.set('La facture de cette commande est requise.');
          this.closePaymentAndRestoreFocus();
          this.load();
        } else if (code === 'invalid_state') {
          this.paymentError.set('Cette commande ne peut pas être marquée comme payée.');
          this.closePaymentAndRestoreFocus();
          this.load();
        } else {
          this.paymentError.set('Impossible d’enregistrer le paiement. Réessayez.');
        }
      },
    });
  }

  requestPreparation(event: Event): void {
    if (this.startingPreparation() || this.order()?.status !== 'VALIDATED') return;
    this.preparationFocusOrigin = event.currentTarget as HTMLElement;
    this.preparationError.set('');
    this.preparationMessage.set('');
    this.confirmingPreparation.set(true);
  }
  cancelPreparation(): void {
    if (!this.startingPreparation()) this.closePreparationAndRestoreFocus();
  }
  closePreparationOnEscape(event: Event): void {
    if (!this.startingPreparation()) {
      event.preventDefault();
      this.closePreparationAndRestoreFocus();
    }
  }
  confirmPreparation(): void {
    const order = this.order();
    if (
      this.startingPreparation() ||
      !this.confirmingPreparation() ||
      !order ||
      order.status !== 'VALIDATED'
    )
      return;
    this.startingPreparation.set(true);
    this.preparationError.set('');
    this.api.startPreparation(order.id, order.updatedAt).subscribe({
      next: () => {
        this.startingPreparation.set(false);
        this.preparationMessage.set('Commande mise en préparation.');
        this.closePreparationAndRestoreFocus();
        this.load();
      },
      error: (failure: unknown) => {
        this.startingPreparation.set(false);
        const code = this.publicErrorCode(failure);
        if (code === 'stale_order') {
          this.preparationError.set('Cette commande a été modifiée entre-temps.');
          this.closePreparationAndRestoreFocus();
          this.load();
        } else if (code === 'invalid_state') {
          this.preparationError.set('Cette commande ne peut plus être mise en préparation.');
          this.closePreparationAndRestoreFocus();
          this.load();
        } else {
          this.preparationError.set('Impossible de mettre la commande en préparation. Réessayez.');
        }
      },
    });
  }

  requestDelivery(event: Event): void {
    if (this.startingDelivery() || this.order()?.status !== 'PREPARATION') return;
    this.deliveryFocusOrigin = event.currentTarget as HTMLElement;
    this.deliveryError.set('');
    this.deliveryMessage.set('');
    this.confirmingDelivery.set(true);
  }
  cancelDelivery(): void {
    if (!this.startingDelivery()) this.closeDeliveryAndRestoreFocus();
  }
  closeDeliveryOnEscape(event: Event): void {
    if (!this.startingDelivery()) {
      event.preventDefault();
      this.closeDeliveryAndRestoreFocus();
    }
  }
  confirmDelivery(): void {
    const order = this.order();
    if (
      this.startingDelivery() ||
      !this.confirmingDelivery() ||
      !order ||
      order.status !== 'PREPARATION'
    )
      return;
    this.startingDelivery.set(true);
    this.deliveryError.set('');
    this.api.startDelivery(order.id, order.updatedAt).subscribe({
      next: () => {
        this.startingDelivery.set(false);
        this.deliveryMessage.set('Livraison démarrée.');
        this.closeDeliveryAndRestoreFocus();
        this.load();
      },
      error: (failure: unknown) => {
        this.startingDelivery.set(false);
        const code = this.publicErrorCode(failure);
        if (code === 'stale_order') {
          this.deliveryError.set('Cette commande a été modifiée entre-temps.');
          this.closeDeliveryAndRestoreFocus();
          this.load();
        } else if (code === 'invalid_state') {
          this.deliveryError.set('Cette commande ne peut pas être mise en livraison.');
          this.closeDeliveryAndRestoreFocus();
          this.load();
        } else {
          this.deliveryError.set('Impossible de démarrer la livraison. Réessayez.');
        }
      },
    });
  }

  requestDelivered(event: Event): void {
    if (this.markingDelivered() || this.order()?.status !== 'DELIVERY') return;
    this.deliveredFocusOrigin = event.currentTarget as HTMLElement;
    this.deliveredError.set('');
    this.deliveredMessage.set('');
    this.confirmingDelivered.set(true);
    this.packagingEntries.set([]);
    this.loadingPackaging.set(false);
    this.packagingLoaded.set(this.order()?.companyId === null);
    if (this.order()?.companyId !== null) {
      this.loadingPackaging.set(true);
      this.packagingApi.listActive().subscribe({
        next: (types) => {
          this.packagingEntries.set(types.map((type) => ({ type, delivered: '0', returned: '0' })));
          this.loadingPackaging.set(false);
          this.packagingLoaded.set(true);
        },
        error: () => {
          this.loadingPackaging.set(false);
          this.deliveredError.set('Impossible de charger les emballages consignés. Réessayez.');
        },
      });
    }
  }
  cancelDelivered(): void {
    if (!this.markingDelivered()) this.closeDeliveredAndRestoreFocus();
  }
  closeDeliveredOnEscape(event: Event): void {
    if (!this.markingDelivered()) {
      event.preventDefault();
      this.closeDeliveredAndRestoreFocus();
    }
  }
  confirmDelivered(): void {
    const order = this.order();
    if (
      this.markingDelivered() ||
      !this.confirmingDelivered() ||
      !order ||
      order.status !== 'DELIVERY'
    )
      return;
    const packaging = order.companyId === null ? undefined : this.packagingRequest();
    if (packaging === null) {
      this.deliveredError.set('Saisissez des quantités entières positives ou nulles.');
      return;
    }
    this.markingDelivered.set(true);
    this.deliveredError.set('');
    this.api.markDelivered(order.id, order.updatedAt, packaging).subscribe({
      next: () => {
        this.markingDelivered.set(false);
        this.deliveredMessage.set('Commande marquée comme livrée.');
        this.closeDeliveredAndRestoreFocus();
        this.load();
      },
      error: (failure: unknown) => {
        this.markingDelivered.set(false);
        const code = this.publicErrorCode(failure);
        if (code === 'stale_order') {
          this.deliveredError.set('Cette commande a été modifiée entre-temps.');
          this.closeDeliveredAndRestoreFocus();
          this.load();
        } else if (code === 'invalid_state') {
          this.deliveredError.set('Cette commande ne peut pas être marquée comme livrée.');
          this.closeDeliveredAndRestoreFocus();
          this.load();
        } else if (code === 'invalid_request') {
          this.deliveredError.set('Les emballages consignés sont invalides. Vérifiez toutes les quantités.');
        } else {
          this.deliveredError.set('Impossible de confirmer la livraison. Réessayez.');
        }
      },
    });
  }

  updatePackagingQuantity(typeID: string, field: 'delivered' | 'returned', event: Event): void {
    const target = event.target;
    if (!(target instanceof HTMLInputElement)) return;
    this.packagingEntries.update((entries) => entries.map((entry) =>
      entry.type.id === typeID ? { ...entry, [field]: target.value } : entry,
    ));
  }

  packagingQuantityInvalid(value: string): boolean {
    if (!/^(0|[1-9][0-9]*)$/.test(value)) return true;
    const quantity = Number(value);
    return !Number.isSafeInteger(quantity) || quantity < 0;
  }

  packagingValue(unitValueCents: number): string {
    const cents = BigInt(unitValueCents);
    return `CHF ${cents / 100n}.${(cents % 100n).toString().padStart(2, '0')}`;
  }

  private packagingRequest(): readonly { packagingTypeId: string; deliveredQuantity: number; returnedQuantity: number }[] | null {
    const entries = this.packagingEntries();
    if (this.loadingPackaging() || !this.packagingLoaded() || entries.some((entry) => this.packagingQuantityInvalid(entry.delivered) || this.packagingQuantityInvalid(entry.returned))) {
      return null;
    }
    return entries.map((entry) => ({
      packagingTypeId: entry.type.id,
      deliveredQuantity: Number(entry.delivered),
      returnedQuantity: Number(entry.returned),
    }));
  }

  canCancel(): boolean {
    const order = this.order();
    return order !== null && order.status === 'PENDING' && order.paymentStatus === 'PENDING';
  }
  requestCancellation(event: Event): void {
    if (this.cancelling() || !this.canCancel()) return;
    this.cancellationFocusOrigin = event.currentTarget as HTMLElement;
    this.cancellationError.set('');
    this.cancellationMessage.set('');
    this.confirmingCancellation.set(true);
  }
  cancelCancellation(): void {
    if (!this.cancelling()) this.closeCancellationAndRestoreFocus();
  }
  closeCancellationOnEscape(event: Event): void {
    if (!this.cancelling()) {
      event.preventDefault();
      this.closeCancellationAndRestoreFocus();
    }
  }
  confirmCancellation(): void {
    const order = this.order();
    if (this.cancelling() || !this.confirmingCancellation() || !order || !this.canCancel()) return;
    this.cancelling.set(true);
    this.cancellationError.set('');
    this.api.cancelOrder(order.id, order.updatedAt).subscribe({
      next: () => {
        this.cancelling.set(false);
        this.cancellationMessage.set('Commande annulée.');
        this.closeCancellationAndRestoreFocus();
        this.load();
      },
      error: (failure: unknown) => {
        this.cancelling.set(false);
        const code = this.publicErrorCode(failure);
        if (code === 'stale_order') this.cancellationError.set('Cette commande a été modifiée entre-temps.');
        else if (code === 'already_cancelled') this.cancellationError.set('Cette commande est déjà annulée.');
        else if (code === 'payment_incompatible') this.cancellationError.set("L’état du paiement interdit cette annulation.");
        else if (code === 'invalid_state') this.cancellationError.set('Cette commande ne peut plus être annulée.');
        else {
          this.cancellationError.set('Impossible d’annuler la commande. Réessayez.');
          return;
        }
        this.closeCancellationAndRestoreFocus();
        this.load();
      },
    });
  }

  openAdd(event: Event): void {
    if (this.order()?.status !== 'PENDING') return;
    this.prepareDialog('add', event);
    this.productSearch.setValue('');
    this.quantity.setValue('1');
    this.selectedProduct.set(null);
    this.searchProducts();
  }
  openUpdate(item: AdminOrderItemDto, event: Event): void {
    if (this.order()?.status !== 'PENDING') return;
    this.prepareDialog('update', event);
    this.selectedItem.set(item);
    this.quantity.setValue(compactProductQuantity(item.quantity));
  }
  openRemove(item: AdminOrderItemDto, event: Event): void {
    if (this.order()?.status !== 'PENDING') return;
    this.prepareDialog('remove', event);
    this.selectedItem.set(item);
  }
  closeDialog(): void {
    if (!this.editing()) this.closeDialogAndRestoreFocus();
  }
  closeDialogOnEscape(event: Event): void {
    if (!this.editing()) {
      event.preventDefault();
      this.closeDialogAndRestoreFocus();
    }
  }
  // La projection de recherche contient déjà stockQuantity : aucun appel Stock supplémentaire n'est requis par résultat.
  searchProducts(): void {
    if (this.searchingProducts()) return;
    this.searchingProducts.set(true);
    this.productsApi.search(this.productSearch.value).subscribe({
      next: (items) => {
        // Un stock strictement positif protège le choix utilisateur, sans remplacer la validation atomique du backend.
        const available = items.filter(isAvailableAdminProduct);
        this.productOptions.set(available);
        const selected = this.selectedProduct();
        if (selected && !available.some((product) => product.id === selected.id)) {
          this.selectedProduct.set(null);
        }
        this.searchingProducts.set(false);
      },
      error: () => {
        this.productOptions.set([]);
        this.searchingProducts.set(false);
        this.editError.set('Impossible de rechercher les produits.');
      },
    });
  }
  chooseProduct(product: AdminProductOption): void {
    if (!isAvailableAdminProduct(product)) return;
    this.selectedProduct.set(product);
    this.editError.set('');
  }
  validIntegerQuantity(): boolean {
    return /^[1-9][0-9]{0,8}$/.test(this.quantity.value);
  }

  // Le stock peut changer après la recherche ou être inférieur à la quantité saisie : l'API tranche à la soumission.
  submitAdd(): void {
    const order = this.order(),
      product = this.selectedProduct();
    if (!order || !product || !isAvailableAdminProduct(product) || !this.validIntegerQuantity() || this.editing()) return;
    this.editing.set(true);
    this.editError.set('');
    this.api.addOrderItem(order.id, product.id, this.quantity.value, order.updatedAt).subscribe({
      next: (updated) => this.completeEdit(updated, 'Produit ajouté à la commande.'),
      error: (failure) => this.failEdit(failure),
    });
  }
  submitUpdate(): void {
    const order = this.order(),
      item = this.selectedItem();
    if (!order || !item || !this.validIntegerQuantity() || this.editing()) return;
    this.editing.set(true);
    this.editError.set('');
    this.api.updateOrderItem(order.id, item.id, this.quantity.value, order.updatedAt).subscribe({
      next: (updated) => this.completeEdit(updated, 'Quantité mise à jour.'),
      error: (failure) => this.failEdit(failure),
    });
  }
  submitRemove(): void {
    const order = this.order(),
      item = this.selectedItem();
    if (!order || !item || this.editing()) return;
    this.editing.set(true);
    this.editError.set('');
    this.api.removeOrderItem(order.id, item.id, order.updatedAt).subscribe({
      next: (updated) => this.completeEdit(updated, 'Produit retiré de la commande.'),
      error: (failure) => this.failEdit(failure),
    });
  }

  paymentLabel(order: AdminOrderDetail): string {
    return adminPaymentLabel(order.paymentMode, order.paymentStatus, order.status);
  }
  eventLabel(event: AdminOrderEventType): string {
    return adminOrderEventLabel(event);
  }
  eventQuantityLabel(event: AdminOrderEvent): string {
    const item = event.item;
    if (item === null) return '';
    if (event.event_type === 'ITEM_ADDED' && item.quantityAfter !== null)
      return `Quantité : ${formatOrderEventQuantity(item.quantityAfter)}`;
    if (
      event.event_type === 'ITEM_UPDATED' &&
      item.quantityBefore !== null &&
      item.quantityAfter !== null
    )
      return `Quantité : ${formatOrderEventQuantity(item.quantityBefore)} → ${formatOrderEventQuantity(item.quantityAfter)}`;
    if (event.event_type === 'ITEM_REMOVED' && item.quantityBefore !== null)
      return `Quantité retirée : ${formatOrderEventQuantity(item.quantityBefore)}`;
    return '';
  }

  private prepareDialog(dialog: Exclude<EditDialog, null>, event: Event): void {
    this.focusOrigin = event.currentTarget as HTMLElement;
    this.dialog.set(dialog);
    this.selectedItem.set(null);
    this.editError.set('');
    this.editPageError.set('');
    this.editMessage.set('');
  }
  // La réponse complète remplace le modèle local car totaux, événements et horodatage peuvent tous avoir changé.
  private completeEdit(updated: AdminOrderDetail, message: string): void {
    this.order.set(updated);
    this.editing.set(false);
    this.editPageError.set('');
    this.editMessage.set(message);
    this.closeDialogAndRestoreFocus();
  }
  private failEdit(failure: unknown): void {
    this.editing.set(false);
    const code = this.publicErrorCode(failure);
    const messages: Record<string, string> = {
      stale_order: 'Cette commande a été modifiée entre-temps.',
      invalid_state: 'Cette commande ne peut plus être modifiée.',
      insufficient_stock: 'Stock insuffisant pour cette quantité.',
      product_unavailable: 'Ce produit n’est plus disponible.',
      duplicate_product: 'Ce produit est déjà présent dans la commande.',
      last_item: 'La dernière ligne ne peut pas être retirée.',
      invalid_quantity: 'Saisissez une quantité entière strictement positive.',
      not_found: 'La commande, la ligne ou le produit est introuvable.',
    };
    this.editError.set(messages[code] ?? 'Impossible de modifier la commande. Réessayez.');
    if (code === 'stale_order' || code === 'invalid_state') {
      this.editPageError.set(this.editError());
      this.closeDialogAndRestoreFocus();
      this.load();
    }
  }
  private closeDialogAndRestoreFocus(): void {
    this.dialog.set(null);
    this.selectedItem.set(null);
    this.selectedProduct.set(null);
    const origin = this.focusOrigin;
    this.focusOrigin = null;
    setTimeout(() => {
      if (origin?.isConnected) origin.focus();
      else this.orderTitle?.nativeElement.focus();
    });
  }
  private closePaymentAndRestoreFocus(): void {
    this.confirmingPayment.set(false);
    const origin = this.paymentFocusOrigin;
    this.paymentFocusOrigin = null;
    setTimeout(() => {
      if (origin?.isConnected) origin.focus();
      else this.orderTitle?.nativeElement.focus();
    });
  }
  private closePreparationAndRestoreFocus(): void {
    this.confirmingPreparation.set(false);
    const origin = this.preparationFocusOrigin;
    this.preparationFocusOrigin = null;
    setTimeout(() => {
      if (origin?.isConnected) origin.focus();
      else this.orderTitle?.nativeElement.focus();
    });
  }
  private closeDeliveryAndRestoreFocus(): void {
    this.confirmingDelivery.set(false);
    const origin = this.deliveryFocusOrigin;
    this.deliveryFocusOrigin = null;
    setTimeout(() => {
      if (origin?.isConnected) origin.focus();
      else this.orderTitle?.nativeElement.focus();
    });
  }
  private closeDeliveredAndRestoreFocus(): void {
    this.confirmingDelivered.set(false);
    const origin = this.deliveredFocusOrigin;
    this.deliveredFocusOrigin = null;
    setTimeout(() => {
      if (origin?.isConnected) origin.focus();
      else this.orderTitle?.nativeElement.focus();
    });
  }
  private closeCancellationAndRestoreFocus(): void {
    this.confirmingCancellation.set(false);
    const origin = this.cancellationFocusOrigin;
    this.cancellationFocusOrigin = null;
    setTimeout(() => {
      if (origin?.isConnected) origin.focus();
      else this.orderTitle?.nativeElement.focus();
    });
  }
  // L'identifiant de route charge le snapshot Order ; la facture est une projection associée après validation.
  private load(): void {
    this.loading.set(true);
    this.error.set(false);
    this.notFound.set(false);
    this.api.getOrder(this.id).subscribe({
      next: (order) => {
        this.order.set(order);
        this.loading.set(false);
        if (order.status === 'PENDING') this.invoice.set(null);
        else
          this.invoicesApi.getByOrder(this.id).subscribe({
            next: (invoice) => this.invoice.set(invoice),
            error: () => this.invoice.set(null),
          });
      },
      error: (failure: unknown) => {
        this.order.set(null);
        this.notFound.set(failure instanceof HttpErrorResponse && failure.status === 404);
        this.error.set(!this.notFound());
        this.loading.set(false);
      },
    });
  }
  private publicErrorCode(failure: unknown): string {
    if (
      !(failure instanceof HttpErrorResponse) ||
      typeof failure.error !== 'object' ||
      failure.error === null
    )
      return '';
    const envelope = failure.error as { error?: { code?: unknown } };
    return typeof envelope.error?.code === 'string' ? envelope.error.code : '';
  }
}

function isAvailableAdminProduct(product: AdminProductOption): boolean {
  const quantity = product.stockQuantity;
  return (
    product.active &&
    quantity != null &&
    /^(?:0|[1-9]\d*)(?:\.\d+)?$/.test(quantity) &&
    /[1-9]/.test(quantity)
  );
}

export function adminOrderEventLabel(event: AdminOrderEventType): string {
  switch (event) {
    case 'CREATED':
      return 'Commande créée';
    case 'VALIDATED':
      return 'Commande validée';
    case 'PREPARATION_STARTED':
      return 'Préparation commencée';
    case 'DELIVERY_STARTED':
      return 'Livraison commencée';
    case 'DELIVERED':
      return 'Commande livrée';
    case 'CANCELLED':
      return 'Commande annulée';
    case 'ITEM_ADDED':
      return 'Produit ajouté';
    case 'ITEM_UPDATED':
      return 'Quantité modifiée';
    case 'ITEM_REMOVED':
      return 'Produit retiré';
    case 'PAYMENT_RECEIVED':
      return 'Paiement reçu';
    case 'PAYMENT_SETTLED_BY_CREDIT':
      return 'Solde réglé par avoir';
  }
}

export function formatOrderEventQuantity(value: string): string {
  return compactProductQuantity(value);
}
