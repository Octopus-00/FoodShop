import { Component, ElementRef, inject, OnInit, signal, ViewChildren } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { forkJoin } from 'rxjs';
import { AdminProductsApiService } from '../../data-access/admin-products-api.service';
import { AdminCreateProductRequest, AdminTaxonomy, AdminTaxCategory } from '../../data-access/admin-products-api.models';
import { CatalogAudience, catalogAudience, catalogAudienceLabel } from '../../shared/catalog-audience';
import { compactProductQuantity } from '../../shared/product-quantity-display';

// L'unité de vente décrit le conditionnement vendu ; son contenu éventuel décrit ce qu'il renferme.
export const PRODUCT_SELLABLE_UNITS = ['PIECE', 'COLIS', 'BOUTEILLE', 'KG'] as const;
export const PRODUCT_CONTENT_UNITS = ['PIECE', 'COLIS', 'BOUTEILLE', 'KG', 'G', 'L', 'ML'] as const;

// Cette page assemble les références Admin et construit une commande Product conforme à PACKAGE_V2.
@Component({ selector: 'app-admin-product-create', imports: [ReactiveFormsModule, MatButtonModule, RouterLink], templateUrl: './admin-product-create.html', styleUrl: './admin-product-create.scss' })
export class AdminProductCreatePage implements OnInit {
  private readonly api = inject(AdminProductsApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  @ViewChildren('field') private fields!: { toArray(): ElementRef<HTMLElement>[] };
  readonly loading = signal(true);
  readonly saving = signal(false);
  readonly error = signal('');
  readonly taxonomy = signal<AdminTaxonomy>({ categories: [], subcategories: [] });
  readonly taxes = signal<AdminTaxCategory[]>([]);
  readonly units = PRODUCT_SELLABLE_UNITS;
  readonly contentUnits = PRODUCT_CONTENT_UNITS;
  readonly audience = signal<CatalogAudience>('INDIVIDUAL');
  readonly audienceLabel = () => catalogAudienceLabel(this.audience());
  readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [trimmedRequiredValidator, Validators.maxLength(255)] }),
    detail: new FormControl('', { nonNullable: true, validators: Validators.maxLength(255) }),
    origin: new FormControl('', { nonNullable: true, validators: Validators.maxLength(100) }),
    categoryId: new FormControl('', { nonNullable: true, validators: Validators.required }),
    subcategoryId: new FormControl('', { nonNullable: true, validators: Validators.required }),
    price: new FormControl('', { nonNullable: true, validators: [Validators.required, exactPriceValidator] }),
    taxCategoryId: new FormControl('', { nonNullable: true, validators: Validators.required }),
    unit: new FormControl('', { nonNullable: true, validators: [Validators.required, supportedProductUnitValidator] }),
    unitQuantity: new FormControl('', { nonNullable: true, validators: exactPositiveDecimalValidator }),
    unitContentValue: new FormControl('', { nonNullable: true, validators: exactPositiveDecimalValidator }),
    unitContentUnit: new FormControl('', { nonNullable: true }),
    weightKg: new FormControl('', { nonNullable: true, validators: exactPositiveDecimalValidator }),
    minimumStock: new FormControl(compactProductQuantity('0.000'), { nonNullable: true, validators: [Validators.required, exactNonNegativeDecimalValidator] }),
    active: new FormControl(true, { nonNullable: true }),
  });

  ngOnInit(): void {
    const rawAudience = this.route.snapshot.queryParamMap.get('customer_type');
    this.audience.set(catalogAudience(rawAudience));
    if (rawAudience !== null && rawAudience !== this.audience()) {
      void this.router.navigate([], { relativeTo: this.route, queryParams: { customer_type: this.audience() }, queryParamsHandling: 'merge', replaceUrl: true });
    }
    forkJoin({ taxonomy: this.api.taxonomy(this.audience()), taxes: this.api.taxCategories() }).subscribe({
      next: ({ taxonomy, taxes }) => { this.taxonomy.set(taxonomy); this.taxes.set(taxes); this.loading.set(false); },
      error: () => { this.loading.set(false); this.error.set('Impossible de charger les données du formulaire.'); },
    });
    this.form.controls.categoryId.valueChanges.subscribe(() => this.form.controls.subcategoryId.setValue(''));
    this.form.controls.unit.valueChanges.subscribe((unit) => this.updateWeightValidation(unit));
    this.updateWeightValidation(this.form.controls.unit.value);
  }
  activeCategories() { return this.taxonomy().categories.filter((x) => x.active); }
  activeSubcategories() { const id = this.form.controls.categoryId.value; return this.taxonomy().subcategories.filter((x) => x.active && x.categoryId === id); }
  activeTaxes() { return this.taxes().filter((x) => x.active); }
  isKg(): boolean { return this.form.controls.unit.value === 'KG'; }
  priceLabel(): string {
    switch (this.form.controls.unit.value) {
      case 'KG': return 'Prix HT par kg (CHF)';
      case 'PIECE': return 'Prix HT par pièce (CHF)';
      case 'COLIS': return 'Prix HT par colis (CHF)';
      case 'BOUTEILLE': return 'Prix HT par bouteille (CHF)';
      default: return 'Prix HT (CHF)';
    }
  }
  // Les montants affichés en CHF sont convertis en centimes avant de franchir la frontière HTTP.
  submit(): void {
    if (this.saving()) return;
    this.error.set('');
    if (this.form.invalid || !this.validContentPair()) { this.form.markAllAsTouched(); setTimeout(() => this.focusFirstInvalid()); return; }
    const value = this.form.getRawValue();
    const priceCents = parseExactCHFCents(value.price);
    if (priceCents === null) { this.focusFirstInvalid(); return; }
    const body: AdminCreateProductRequest = {
      name: value.name, detail: nullable(value.detail), origin: nullable(value.origin),
      category_id: value.categoryId, subcategory_id: value.subcategoryId, price_cents: priceCents,
      tax_category_id: value.taxCategoryId, unit: value.unit, unit_quantity: nullable(value.unitQuantity),
      unit_content_value: nullable(value.unitContentValue), unit_content_unit: nullable(value.unitContentUnit),
      weight_kg: nullable(value.weightKg), minimum_stock: value.minimumStock, active: value.active,
    };
    this.saving.set(true);
    this.api.createProduct(body, this.audience()).subscribe({
      next: () => void this.router.navigate(['/admin/products'], { queryParams: { customer_type: this.audience() }, state: { productCreated: true } }),
      error: () => { this.saving.set(false); this.error.set('Impossible de créer le produit. Réessayez.'); },
    });
  }
  validContentPair(): boolean { const v = this.form.getRawValue(); return Boolean(v.unitContentValue) === Boolean(v.unitContentUnit); }
  private updateWeightValidation(unit: string): void {
    this.form.controls.weightKg.setValidators(unit === 'KG' ? [Validators.required, exactPositiveDecimalValidator] : exactPositiveDecimalValidator);
    this.form.controls.weightKg.updateValueAndValidity({ emitEvent: false });
  }
  private focusFirstInvalid(): void { const target = this.fields.toArray().map((x) => x.nativeElement).find((x) => x.getAttribute('aria-invalid') === 'true'); target?.focus(); }
}

function nullable(value: string): string | null { const trimmed = value.trim(); return trimmed === '' ? null : trimmed; }
function trimmedRequiredValidator(control: { value: string }) { return control.value.replace(/^ +| +$/g, '') === '' ? { required: true } : null; }
export function parseExactCHFCents(value: string): number | null {
  const match = /^(\d+)(?:\.(\d{1,2}))?$/.exec(value);
  if (!match) return null;
  const cents = Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'));
  return Number.isSafeInteger(cents) && cents > 0 && cents <= 2147483647 ? cents : null;
}
function exactPriceValidator(control: { value: string }) { return parseExactCHFCents(control.value) === null ? { price: true } : null; }
function supportedProductUnitValidator(control: { value: string }) { return control.value === '' || PRODUCT_SELLABLE_UNITS.includes(control.value as typeof PRODUCT_SELLABLE_UNITS[number]) ? null : { unit: true }; }
function exactPositiveDecimalValidator(control: { value: string }) { return control.value === '' || /^(?=.*[1-9])\d{1,9}(?:\.\d{1,3})?$/.test(control.value) ? null : { decimal: true }; }
function exactNonNegativeDecimalValidator(control: { value: string }) { return /^\d{1,9}(?:\.\d{1,3})?$/.test(control.value) ? null : { decimal: true }; }
