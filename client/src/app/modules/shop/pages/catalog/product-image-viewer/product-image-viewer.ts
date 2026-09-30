import { Component, inject, signal } from '@angular/core';
import { DIALOG_DATA, DialogRef } from '@angular/cdk/dialog';
import { TranslocoPipe } from '@jsverse/transloco';

export interface ProductImageViewerData {
  readonly imageUrl: string;
  readonly productName: string;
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
  readonly imageFailed = signal(false);
  private readonly dialogRef = inject<DialogRef<void, ProductImageViewer>>(DialogRef);

  close(): void {
    // Le composant demande sa fermeture au DialogRef sans connaître son parent.
    this.dialogRef.close();
  }
}
