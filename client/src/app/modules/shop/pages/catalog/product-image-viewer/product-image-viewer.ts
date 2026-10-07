import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { DIALOG_DATA, DialogRef } from '@angular/cdk/dialog';
import { TranslocoPipe } from '@jsverse/transloco';

export interface ProductImageViewerData {
  readonly productId: string;
  readonly name: string;
  readonly thumbnailUrl: string | null;
  readonly imageUrl: string | null;
}

/** Dialog de présentation alimentée par DIALOG_DATA ; CDK gère le cycle overlay et le focus. */
@Component({
  selector: 'app-product-image-viewer',
  standalone: true,
  imports: [TranslocoPipe],
  templateUrl: './product-image-viewer.html',
  styleUrl: './product-image-viewer.scss',
})
export class ProductImageViewer {
  readonly data = inject<ProductImageViewerData>(DIALOG_DATA);
  private readonly destroyRef = inject(DestroyRef);
  private readonly dialogRef = inject<DialogRef<void, ProductImageViewer>>(DialogRef);
  private readonly originalState = signal<{
    readonly productId: string;
    readonly url: string | null;
    readonly status: 'loading' | 'loaded' | 'error' | 'absent';
  }>({
    productId: this.data.productId,
    url: this.data.imageUrl,
    status: this.data.imageUrl === null ? 'absent' : 'loading',
  });
  private destroyed = false;

  readonly previewUrl = computed(() => {
    const thumbnailUrl = this.data.thumbnailUrl;
    return thumbnailUrl !== null && thumbnailUrl !== this.data.imageUrl ? thumbnailUrl : null;
  });
  readonly originalLoaded = computed(() => this.originalState().status === 'loaded');
  readonly originalFailed = computed(() => this.originalState().status === 'error');
  readonly noImage = computed(
    () => this.previewUrl() === null && this.originalState().status === 'absent',
  );

  constructor() {
    this.destroyRef.onDestroy(() => {
      this.destroyed = true;
    });
  }

  markOriginalLoaded(productId: string, imageUrl: string): void {
    this.setOriginalStatus('loaded', productId, imageUrl);
  }

  markOriginalError(productId: string, imageUrl: string): void {
    this.setOriginalStatus('error', productId, imageUrl);
  }

  close(): void {
    // Le composant demande sa fermeture au DialogRef sans connaître son parent.
    this.dialogRef.close();
  }

  private setOriginalStatus(
    status: 'loaded' | 'error',
    productId: string,
    imageUrl: string,
  ): void {
    const current = this.originalState();
    if (
      this.destroyed ||
      this.data.productId !== productId ||
      this.data.imageUrl !== imageUrl ||
      current.productId !== productId ||
      current.url !== imageUrl
    ) {
      return;
    }
    this.originalState.set({ productId, url: imageUrl, status });
  }
}
