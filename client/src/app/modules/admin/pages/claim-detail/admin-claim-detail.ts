import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { AdminClaimsApiService } from '../../data-access/admin-claims-api.service';
import {
  AdminClaimDetail,
  AdminClaimOutcomeType,
} from '../../data-access/admin-claims-api.models';
import {
  adminClaimEventLabel,
  adminClaimOutcomeLabel,
  adminClaimReasonLabel,
  adminClaimStatusLabel,
  adminReplacementEventLabel,
  adminReplacementStatusLabel,
  formatAdminCHF,
} from '../../shared/admin-formatters';
import { formatProductQuantity } from '../../shared/product-quantity-display';
import { formatCivilDate } from '../../../../shared/civil-date';

const ID = /^[1-9][0-9]*$/;

@Component({
  selector: 'app-admin-claim-detail',
  imports: [DatePipe, MatButtonModule, ReactiveFormsModule, RouterLink],
  templateUrl: './admin-claim-detail.html',
  styleUrl: './admin-claim-detail.scss',
})
/** Présente la Claim sur son OrderItem snapshot, sa décision, son outcome et son éventuel Replacement. */
export class AdminClaimDetailPage implements OnInit {
  private readonly api = inject(AdminClaimsApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly id = this.route.snapshot.paramMap.get('id') ?? '';
  private loadGeneration = 0;

  readonly detail = signal<AdminClaimDetail | null>(null);
  readonly loading = signal(true);
  readonly notFound = signal(false);
  readonly error = signal(false);
  readonly decisionPending = signal(false);
  readonly decisionError = signal<string | null>(null);
  readonly replacementPending = signal(false);
  readonly replacementError = signal<string | null>(null);
  readonly decisionForm = new FormGroup({
    outcome: new FormControl<AdminClaimOutcomeType | null>(null),
    comment: new FormControl<string | null>(null, Validators.maxLength(1000)),
  });

  readonly reasonLabel = adminClaimReasonLabel;
  readonly statusLabel = adminClaimStatusLabel;
  readonly eventLabel = adminClaimEventLabel;
  readonly outcomeLabel = adminClaimOutcomeLabel;
  readonly formatCHF = formatAdminCHF;
  // Le formatter agit sur la présentation ; productUnit reste celle du snapshot historique concerné.
  readonly formatQuantity = formatProductQuantity;
  readonly replacementStatusLabel = adminReplacementStatusLabel;
  readonly replacementEventLabel = adminReplacementEventLabel;
  readonly formatDateOnly = formatCivilDate;

  ngOnInit(): void {
    this.load();
  }

  retry(): void {
    if (!this.loading()) this.load();
  }

  // Accepter ou refuser décide la Claim ; accepter exige en plus le traitement concret à matérialiser.
  accept(): void {
    const outcome = this.decisionForm.controls.outcome.value;
    if (this.decisionPending()) return;
    if (outcome === null) {
      this.decisionError.set('Choisissez Avoir ou Remplacement.');
      return;
    }
    if (this.decisionForm.controls.comment.invalid) {
      this.decisionError.set('Le commentaire de décision ne peut pas dépasser 1000 caractères.');
      return;
    }
    this.mutate(() => this.api.acceptClaim(this.id, {
      outcome: { type: outcome },
      decision_comment: this.decisionForm.controls.comment.value,
    }));
  }

  refuse(): void {
    if (this.decisionPending()) return;
    if (this.decisionForm.controls.comment.invalid) {
      this.decisionError.set('Le commentaire de décision ne peut pas dépasser 1000 caractères.');
      return;
    }
    this.mutate(() => this.api.refuseClaim(this.id, {
      decision_comment: this.decisionForm.controls.comment.value,
    }));
  }

  // Les boutons reflètent le statut connu, tandis que l'API valide réellement chaque transition logistique.
  prepareReplacement(): void {
    const replacement = this.detail()?.replacement;
    if (!replacement || replacement.status !== 'PENDING' || this.replacementPending()) return;
    this.mutateReplacement(() => this.api.prepareReplacement(replacement.id));
  }

  deliverReplacement(): void {
    const replacement = this.detail()?.replacement;
    if (!replacement || replacement.status !== 'PREPARED' || this.replacementPending()) return;
    this.mutateReplacement(() => this.api.deliverReplacement(replacement.id));
  }

  employeeAuthor(current: AdminClaimDetail): boolean {
    return current.order.createdByUserId !== current.order.customerUserId;
  }

  customer(current: AdminClaimDetail): string {
    return current.order.customerName ?? current.order.customerNumber ?? current.order.customerEmail
      ?? `Client ${current.order.customerUserId}`;
  }

  // La réponse terminale remplace directement le détail car plusieurs relations peuvent être créées atomiquement.
  private mutate(request: () => ReturnType<AdminClaimsApiService['acceptClaim']>): void {
    this.decisionPending.set(true);
    this.decisionError.set(null);
    request().subscribe({
      next: (value) => {
        this.loadGeneration++;
        this.detail.set(value);
        this.decisionPending.set(false);
        this.decisionError.set(null);
      },
      error: (failure: unknown) => this.handleDecisionError(failure),
    });
  }

  private handleDecisionError(failure: unknown): void {
    this.decisionPending.set(false);
    const code = failure instanceof HttpErrorResponse ? failure.error?.error?.code : undefined;
    if (failure instanceof HttpErrorResponse && failure.status === 409 && code === 'claim_already_resolved') {
      this.decisionError.set('Cette réclamation a déjà été traitée.');
      this.load(true);
      return;
    }
    if (failure instanceof HttpErrorResponse && failure.status === 409 && code === 'credit_note_amount_too_small') {
      this.decisionError.set('Le montant de cette réclamation est insuffisant pour créer un avoir.');
    } else if (code === 'invalid_outcome') {
      this.decisionError.set('Choisissez Avoir ou Remplacement.');
    } else if (code === 'invalid_decision_comment') {
      this.decisionError.set('Le commentaire de décision est invalide.');
    } else if (failure instanceof HttpErrorResponse && failure.status === 404) {
      this.decisionError.set('Cette réclamation est introuvable.');
    } else if (failure instanceof HttpErrorResponse && failure.status === 403) {
      this.decisionError.set('Vous n’avez pas accès à cette action.');
    } else {
      this.decisionError.set('Impossible d’enregistrer la décision. Réessayez.');
    }
  }

  private mutateReplacement(request: () => ReturnType<AdminClaimsApiService['prepareReplacement']>): void {
    this.replacementPending.set(true);
    this.replacementError.set(null);
    request().subscribe({
      next: (value) => {
        this.loadGeneration++;
        this.detail.set(value);
        this.replacementPending.set(false);
      },
      error: (failure: unknown) => this.handleReplacementError(failure),
    });
  }

  private handleReplacementError(failure: unknown): void {
    this.replacementPending.set(false);
    const code = failure instanceof HttpErrorResponse ? failure.error?.error?.code : undefined;
    if (failure instanceof HttpErrorResponse && failure.status === 409 && code === 'replacement_insufficient_stock') {
      this.replacementError.set('Stock insuffisant pour préparer ce remplacement.');
      return;
    }
    if (failure instanceof HttpErrorResponse && failure.status === 409 && code === 'invalid_replacement_transition') {
      this.replacementError.set('Ce remplacement a déjà changé d’état.');
      this.load(false, true);
      return;
    }
    if (failure instanceof HttpErrorResponse && failure.status === 404 && code === 'replacement_not_found') {
      this.replacementError.set('Ce remplacement est introuvable.');
      this.load(false, true);
      return;
    }
    if (failure instanceof HttpErrorResponse && failure.status === 403) {
      this.replacementError.set('Vous n’avez pas accès à cette action.');
    } else {
      this.replacementError.set('Impossible de mettre à jour le remplacement. Réessayez.');
    }
  }

  // La génération protège la page contre une réponse de rechargement devenue obsolète après une action.
  private load(preserveDecisionError = false, preserveReplacementError = false): void {
    const generation = ++this.loadGeneration;
    this.detail.set(null);
    this.error.set(false);
    this.notFound.set(false);
    if (!preserveDecisionError) this.decisionError.set(null);
    if (!preserveReplacementError) this.replacementError.set(null);
    if (!ID.test(this.id)) {
      this.loading.set(false);
      this.notFound.set(true);
      return;
    }
    this.loading.set(true);
    this.api.getClaim(this.id).subscribe({
      next: (value) => {
        if (generation !== this.loadGeneration) return;
        this.detail.set(value);
        this.loading.set(false);
      },
      error: (failure: unknown) => {
        if (generation !== this.loadGeneration) return;
        this.loading.set(false);
        if (failure instanceof HttpErrorResponse && failure.status === 404) this.notFound.set(true);
        else this.error.set(true);
      },
    });
  }
}
