import { CdkTrapFocus } from '@angular/cdk/a11y';
import { Component, ElementRef, inject, OnInit, signal, ViewChild, ViewChildren } from '@angular/core';
import { AbstractControl, FormControl, FormGroup, ReactiveFormsModule, ValidationErrors, ValidatorFn, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatInputModule } from '@angular/material/input';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { AdminCompaniesApiService } from '../../data-access/admin-companies-api.service';
import { AdminCompanyDetail, AdminCompanyEmployeeAssociation, AdminUpdateCompanyRequest } from '../../data-access/admin-companies-api.models';
import { AdminCompanyPackagingApiService } from '../../data-access/admin-company-packaging-api.service';
import { CreatePackagingMovementRequest, PackagingBalanceItem, PackagingMovement, PackagingMovementType } from '../../data-access/admin-company-packaging-api.models';
import { AdminUsersApiService } from '../../data-access/admin-users-api.service';
import { AdminUser } from '../../data-access/admin-users-api.models';

@Component({
  selector: 'app-admin-company-detail',
  imports: [CdkTrapFocus, ReactiveFormsModule, MatButtonModule, MatInputModule, RouterLink],
  templateUrl: './admin-company-detail.html',
  styleUrl: './admin-company-detail.scss',
})
/** Agrège la Company, son compte principal, ses Employees et son suivi d'emballages sur une même page Admin. */
export class AdminCompanyDetailPage implements OnInit {
  private readonly api = inject(AdminCompaniesApiService);
  private readonly usersApi = inject(AdminUsersApiService);
  private readonly packagingApi = inject(AdminCompanyPackagingApiService);
  private readonly route = inject(ActivatedRoute);
  @ViewChildren('field') private fields!: { toArray(): ElementRef<HTMLElement>[] };
  @ViewChildren('movementField') private movementFields!: { toArray(): ElementRef<HTMLElement>[] };
  @ViewChild('deactivateTrigger', { read: ElementRef }) private deactivateTrigger?: ElementRef<HTMLButtonElement>;
  @ViewChild('associateTrigger', { read: ElementRef }) private associateTrigger?: ElementRef<HTMLButtonElement>;
  @ViewChild('employeeSectionTitle', { read: ElementRef }) private employeeSectionTitle?: ElementRef<HTMLElement>;
  @ViewChild('packagingSectionTitle', { read: ElementRef }) private packagingSectionTitle?: ElementRef<HTMLElement>;
  private permissionTrigger?: HTMLElement;
  private packagingTrigger?: HTMLElement;

  readonly loading = signal(true);
  readonly loadError = signal('');
  readonly saving = signal(false);
  readonly changingActive = signal(false);
  readonly confirmingDeactivation = signal(false);
  readonly error = signal('');
  readonly message = signal('');
  readonly company = signal<AdminCompanyDetail | null>(null);
  readonly employees = signal<AdminCompanyEmployeeAssociation[]>([]);
  readonly employeesLoading = signal(true);
  readonly employeesError = signal('');
  readonly employeeMessage = signal('');
  readonly associationDialog = signal(false);
  readonly employeeSearch = new FormControl('', { nonNullable: true });
  readonly employeeCandidates = signal<AdminUser[]>([]);
  readonly employeeSearchLoading = signal(false);
  readonly employeeSearchError = signal('');
  readonly selectedEmployeeID = signal('');
  readonly associatingEmployee = signal(false);
  readonly associationError = signal('');
  readonly permissionDeactivation = signal<AdminCompanyEmployeeAssociation | null>(null);
  readonly changingPermissionID = signal('');
  readonly permissionMutationError = signal('');
  readonly packagingBalance = signal<readonly PackagingBalanceItem[]>([]);
  readonly packagingMovements = signal<readonly PackagingMovement[]>([]);
  readonly packagingLoading = signal(true);
  readonly packagingError = signal('');
  readonly packagingMessage = signal('');
  readonly movementDialog = signal<Exclude<PackagingMovementType, 'DELIVERY'> | null>(null);
  readonly movementSaving = signal(false);
  readonly movementError = signal('');
  readonly movementForm = new FormGroup({
    packagingTypeId: new FormControl('', { nonNullable: true, validators: Validators.required }),
    quantity: new FormControl('', { nonNullable: true, validators: signedNonZeroInteger }),
    occurredAt: new FormControl('', { nonNullable: true, validators: rfc3339Timestamp }),
    reason: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(500) }),
  });
  readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(255) }),
    email: new FormControl('', { nonNullable: true, validators: optionalEmail }),
    phone: new FormControl('', { nonNullable: true, validators: optionalTrimmedText(50) }),
    address: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(255) }),
    postalCode: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(20) }),
    locality: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(100) }),
    country: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(100) }),
  });

  ngOnInit(): void { this.load(); this.loadEmployees(); this.loadPackaging(); }

  // Solde et mouvements sont deux projections complémentaires du suivi d'emballages de cette Company.
  loadPackaging(statusMessage = '', restoreFocus = false): void {
    const companyID = this.route.snapshot.paramMap.get('id') ?? '';
    this.packagingLoading.set(true); this.packagingError.set('');
    this.packagingApi.getBalance(companyID).subscribe({
      next: (balance) => {
        this.packagingApi.getMovements(companyID).subscribe({
          next: (movements) => { this.packagingBalance.set(balance); this.packagingMovements.set(movements); this.packagingLoading.set(false); if (statusMessage) this.packagingMessage.set(statusMessage); if (restoreFocus) this.restorePackagingFocus(); },
          error: () => { this.packagingLoading.set(false); this.packagingError.set("Impossible de charger l'historique des emballages."); if (restoreFocus) this.restorePackagingFocus(); },
        });
      },
      error: () => { this.packagingLoading.set(false); this.packagingError.set('Impossible de charger le solde des emballages.'); if (restoreFocus) this.restorePackagingFocus(); },
    });
  }

  openMovementDialog(type: Exclude<PackagingMovementType, 'DELIVERY'>, trigger: EventTarget | null): void {
    if (this.movementSaving() || this.packagingBalance().length === 0) return;
    this.packagingTrigger = trigger instanceof HTMLElement ? trigger : undefined;
    this.movementError.set(''); this.packagingMessage.set('');
    this.movementForm.controls.quantity.setValidators(type === 'RETURN' ? positiveInteger : signedNonZeroInteger);
    this.movementForm.reset({ packagingTypeId: this.packagingBalance()[0].packagingTypeId, quantity: '', occurredAt: new Date().toISOString(), reason: '' });
    this.movementDialog.set(type);
  }

  closeMovementDialog(): void {
    this.movementDialog.set(null);
    this.restorePackagingFocus();
  }

  private restorePackagingFocus(): void {
    const trigger = this.packagingTrigger;
    setTimeout(() => (trigger?.isConnected ? trigger : this.packagingSectionTitle?.nativeElement)?.focus());
  }

  createMovement(): void {
    const type = this.movementDialog();
    if (!type || this.movementSaving()) return;
    if (this.movementForm.invalid) {
      this.movementForm.markAllAsTouched();
      setTimeout(() => this.movementFields.toArray().map((field) => field.nativeElement).find((field) => field.getAttribute('aria-invalid') === 'true')?.focus());
      return;
    }
    const value = this.movementForm.getRawValue();
    const quantity = Number(value.quantity);
    const request: CreatePackagingMovementRequest = {
      packaging_type_id: value.packagingTypeId, movement_type: type, occurred_at: value.occurredAt, reason: value.reason.trim(),
      ...(type === 'RETURN' ? { quantity } : { quantity_delta: quantity }),
    };
    this.movementSaving.set(true); this.movementError.set('');
    this.packagingApi.createMovement(this.route.snapshot.paramMap.get('id') ?? '', request).subscribe({
      next: () => { this.movementSaving.set(false); this.movementDialog.set(null); this.loadPackaging('Mouvement enregistré.', true); },
      error: (failure: unknown) => {
        this.movementSaving.set(false);
        const code = publicErrorCode(failure);
        this.movementError.set({
          company_inactive: 'La société est inactive. Aucun nouveau mouvement manuel ne peut être ajouté.',
          opening_balance_exists: 'Un solde initial existe déjà pour ce type. Utilisez un ajustement.',
          not_found: 'La société ou le type d’emballage est introuvable.',
        }[code ?? ''] ?? "Impossible d'enregistrer le mouvement.");
      },
    });
  }

  movementLabel(type: PackagingMovementType): string {
    return { DELIVERY: 'Livré', RETURN: 'Retour', ADJUSTMENT: 'Ajustement', OPENING_BALANCE: 'Solde initial' }[type];
  }

  isNegative(value: bigint): boolean { return value < BigInt(0); }
  signedQuantity(value: bigint): string { return `${value > BigInt(0) ? '+' : ''}${value}`; }
  formatMoney(cents: number): string { return `CHF ${(cents / 100).toFixed(2)}`; }

  // Une association Employee autorise un utilisateur à agir pour la Company sans en faire le compte principal.
  loadEmployees(statusMessage = ''): void {
    const companyID = this.route.snapshot.paramMap.get('id') ?? '';
    this.employeesLoading.set(true); this.employeesError.set('');
    this.api.listCompanyEmployees(companyID).subscribe({
      next: (items) => { this.employees.set(items); this.employeesLoading.set(false); if (statusMessage) this.employeeMessage.set(statusMessage); },
      error: () => { this.employeesLoading.set(false); this.employeesError.set('Impossible de charger les employés associés.'); },
    });
  }

  openAssociationDialog(): void {
    if (this.associatingEmployee()) return;
    this.employeeMessage.set(''); this.associationError.set(''); this.selectedEmployeeID.set('');
    this.associationDialog.set(true); this.searchEmployees();
  }

  closeAssociationDialog(): void {
    const trigger = this.associateTrigger?.nativeElement;
    this.associationDialog.set(false);
    setTimeout(() => (trigger?.isConnected ? trigger : this.employeeSectionTitle?.nativeElement)?.focus());
  }

  searchEmployees(): void {
    if (this.employeeSearchLoading()) return;
    this.employeeSearchLoading.set(true); this.employeeSearchError.set('');
    this.usersApi.list({ page: 1, limit: 100, search: this.employeeSearch.value, role: 'EMPLOYEE', customerType: 'INDIVIDUAL', active: '' }).subscribe({
      next: (page) => {
        const associated = new Set(this.employees().map((item) => item.employee.id));
        this.employeeCandidates.set(page.items.filter((user) => !associated.has(user.id)));
        this.employeeSearchLoading.set(false);
      },
      error: () => { this.employeeSearchLoading.set(false); this.employeeSearchError.set('Impossible de rechercher les employés.'); },
    });
  }

  selectEmployee(id: string): void { this.selectedEmployeeID.set(id); }

  associateEmployee(): void {
    const companyID = this.route.snapshot.paramMap.get('id') ?? '';
    const employeeID = this.selectedEmployeeID();
    if (!employeeID || this.associatingEmployee()) return;
    this.associatingEmployee.set(true); this.associationError.set('');
    this.api.associateCompanyEmployee(companyID, employeeID).subscribe({
      next: () => { this.associatingEmployee.set(false); this.associationDialog.set(false); this.loadEmployees('Employé associé.'); },
      error: (failure: unknown) => {
        this.associatingEmployee.set(false);
        this.associationError.set(publicErrorCode(failure) === 'association_already_exists' ? 'Cet employé est déjà associé à cette société.' : "Impossible d'associer cet employé.");
      },
    });
  }

  requestPermissionDeactivation(association: AdminCompanyEmployeeAssociation, trigger: EventTarget | null): void {
    if (!association.active || this.changingPermissionID()) return;
    this.permissionTrigger = trigger instanceof HTMLElement ? trigger : undefined;
    this.employeeMessage.set(''); this.permissionMutationError.set('');
    this.permissionDeactivation.set(association);
  }

  cancelPermissionDeactivation(): void {
    const trigger = this.permissionTrigger;
    this.permissionDeactivation.set(null);
    setTimeout(() => (trigger?.isConnected ? trigger : this.employeeSectionTitle?.nativeElement)?.focus());
  }

  deactivatePermission(): void {
    const association = this.permissionDeactivation();
    if (!association) return;
    this.changePermission(association, false);
  }

  activatePermission(association: AdminCompanyEmployeeAssociation): void {
    this.changePermission(association, true);
  }

  // Le détail Company est la source du formulaire ; les sous-ressources conservent leurs propres états de chargement.
  load(statusMessage = ''): void {
    this.loading.set(true);
    this.loadError.set('');
    this.api.getCompany(this.route.snapshot.paramMap.get('id') ?? '').subscribe({
      next: (company) => {
        this.company.set(company);
        this.resetForm(company);
        this.loading.set(false);
        if (statusMessage) this.message.set(statusMessage);
      },
      error: (failure: unknown) => {
        this.loading.set(false);
        this.loadError.set(httpStatus(failure) === 404 ? 'Société introuvable.' : 'Impossible de charger la société.');
      },
    });
  }

  submit(): void {
    const company = this.company();
    if (!company || this.saving()) return;
    this.error.set('');
    this.message.set('');
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      setTimeout(() => this.focusFirstInvalid());
      return;
    }
    const value = this.form.getRawValue();
    const input: AdminUpdateCompanyRequest = {
      name: value.name.trim(), email: nullable(value.email), phone: nullable(value.phone),
      address: value.address.trim(), postal_code: value.postalCode.trim(), locality: value.locality.trim(),
      country: value.country.trim(), expected_updated_at: company.updatedAt,
    };
    this.saving.set(true);
    this.api.updateCompany(company.id, input).subscribe({
      next: (updated) => {
        this.company.set(updated);
        this.resetForm(updated);
        this.saving.set(false);
        this.message.set('Société mise à jour.');
      },
      error: (failure: unknown) => {
        this.saving.set(false);
        if (publicErrorCode(failure) === 'stale_company') {
          this.load('La société a été modifiée entre-temps. Les données ont été rechargées.');
          return;
        }
        this.error.set('Impossible de mettre à jour la société.');
      },
    });
  }

  requestDeactivation(): void {
    if (!this.company()?.active || this.changingActive()) return;
    this.error.set('');
    this.message.set('');
    this.confirmingDeactivation.set(true);
  }

  cancelDeactivation(): void {
    const trigger = this.deactivateTrigger?.nativeElement;
    this.confirmingDeactivation.set(false);
    setTimeout(() => trigger?.focus());
  }

  deactivate(): void {
    if (!this.confirmingDeactivation()) return;
    this.changeActive(false);
  }

  activate(): void { this.changeActive(true); }

  private resetForm(company: AdminCompanyDetail): void {
    this.form.reset({ name: company.name, email: company.email ?? '', phone: company.phone ?? '', address: company.address, postalCode: company.postalCode, locality: company.locality, country: company.country });
  }

  private changeActive(active: boolean): void {
    const company = this.company();
    if (!company || this.changingActive() || company.active === active) return;
    this.changingActive.set(true);
    this.confirmingDeactivation.set(false);
    this.error.set('');
    this.message.set('');
    const request = active
      ? this.api.activateCompany(company.id, company.updatedAt)
      : this.api.deactivateCompany(company.id, company.updatedAt);
    request.subscribe({
      next: () => {
        this.changingActive.set(false);
        this.load(active ? 'Société réactivée.' : 'Société désactivée.');
      },
      error: (failure: unknown) => {
        this.changingActive.set(false);
        const code = publicErrorCode(failure);
        if (code === 'stale_company') {
          this.load('La société a été modifiée entre-temps. Les données ont été rechargées.');
          return;
        }
        this.error.set({
          already_active: 'La société est déjà active.',
          already_inactive: 'La société est déjà inactive.',
          not_found: 'Société introuvable.',
        }[code ?? ''] ?? "Impossible de modifier l'état de la société.");
      },
    });
  }

  private changePermission(association: AdminCompanyEmployeeAssociation, active: boolean): void {
    if (this.changingPermissionID() || association.active === active) return;
    const companyID = this.route.snapshot.paramMap.get('id') ?? '';
    this.changingPermissionID.set(association.employee.id);
    this.permissionDeactivation.set(null);
    this.permissionMutationError.set(''); this.employeeMessage.set('');
    const request = active
      ? this.api.activateCompanyEmployee(companyID, association.employee.id, association.updatedAt)
      : this.api.deactivateCompanyEmployee(companyID, association.employee.id, association.updatedAt);
    request.subscribe({
      next: () => {
        this.changingPermissionID.set('');
        this.loadEmployees(active ? 'Association réactivée.' : 'Association désactivée.');
      },
      error: (failure: unknown) => {
        this.changingPermissionID.set('');
        const code = publicErrorCode(failure);
        if (code === 'stale_employee_permission' || code === 'already_active' || code === 'already_inactive') {
          const message = code === 'stale_employee_permission'
            ? "L'association a été modifiée entre-temps. Les données ont été rechargées."
            : code === 'already_active' ? "L'association est déjà active. Les données ont été rechargées." : "L'association est déjà inactive. Les données ont été rechargées.";
          this.loadEmployees(message);
          return;
        }
        this.permissionMutationError.set('Impossible de modifier cette association.');
      },
    });
  }

  private focusFirstInvalid(): void {
    this.fields.toArray().map((field) => field.nativeElement).find((field) => field.getAttribute('aria-invalid') === 'true')?.focus();
  }
}

function nullable(value: string): string | null { const trimmed = value.trim(); return trimmed === '' ? null : trimmed; }
function runeLength(value: string): number { return Array.from(value).length; }
function requiredTrimmedText(maximum: number): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null => { const value = control.value.trim(); return value === '' || runeLength(value) > maximum ? { text: true } : null; };
}
function optionalTrimmedText(maximum: number): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null => { const value = control.value.trim(); return value !== '' && runeLength(value) > maximum ? { text: true } : null; };
}
function optionalEmail(control: AbstractControl<string>): ValidationErrors | null {
  const value = control.value, trimmed = value.trim();
  if (trimmed === '') return null;
  if (value !== trimmed || runeLength(trimmed) > 255) return { email: true };
  return Validators.email(control);
}
function signedNonZeroInteger(control: AbstractControl<string>): ValidationErrors | null {
  if (!/^-?[1-9][0-9]*$/.test(control.value)) return { integer: true };
  const value = Number(control.value);
  return Number.isSafeInteger(value) && value !== 0 ? null : { integer: true };
}
function positiveInteger(control: AbstractControl<string>): ValidationErrors | null {
  if (!/^[1-9][0-9]*$/.test(control.value)) return { integer: true };
  return Number.isSafeInteger(Number(control.value)) ? null : { integer: true };
}
function rfc3339Timestamp(control: AbstractControl<string>): ValidationErrors | null {
  return /^\d{4}-\d{2}-\d{2}T/.test(control.value) && !Number.isNaN(Date.parse(control.value)) ? null : { timestamp: true };
}
function httpStatus(value: unknown): number | null {
  return typeof value === 'object' && value !== null && typeof (value as Record<string, unknown>)['status'] === 'number' ? (value as Record<string, number>)['status'] : null;
}
function publicErrorCode(value: unknown): string | null {
  if (typeof value !== 'object' || value === null) return null;
  const body = (value as Record<string, unknown>)['error'];
  if (typeof body !== 'object' || body === null) return null;
  const error = (body as Record<string, unknown>)['error'];
  if (typeof error !== 'object' || error === null) return null;
  const code = (error as Record<string, unknown>)['code'];
  return typeof code === 'string' ? code : null;
}
