import { Component, inject, signal } from '@angular/core';
import { DIALOG_DATA, DialogRef } from '@angular/cdk/dialog';

export interface ProductImageViewerData {
  readonly imageUrl: string;
  readonly productName: string;
}

@Component({
  selector: 'app-product-image-viewer',
  standalone: true,
  templateUrl: './product-image-viewer.html',
  styleUrl: './product-image-viewer.scss',
})
export class ProductImageViewer {
  readonly data = inject<ProductImageViewerData>(DIALOG_DATA);
  readonly imageFailed = signal(false);
  private readonly dialogRef = inject<DialogRef<void, ProductImageViewer>>(DialogRef);

  close(): void {
    this.dialogRef.close();
  }
}
