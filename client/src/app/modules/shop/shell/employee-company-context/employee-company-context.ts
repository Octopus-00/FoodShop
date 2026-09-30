import { Component, inject, OnInit } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { TranslocoPipe } from '@jsverse/transloco';

import { ShopContextService } from '../shop-context';

@Component({
  selector: 'app-employee-company-context',
  imports: [MatButtonModule, MatProgressSpinnerModule, TranslocoPipe],
  templateUrl: './employee-company-context.html',
  styleUrl: './employee-company-context.scss',
})
export class EmployeeCompanyContext implements OnInit {
  readonly context = inject(ShopContextService);

  ngOnInit(): void {
    this.context.initialize();
  }

  select(event: Event): void {
    // La sélection indique pour quelle Company l'Employee agit ; elle n'accorde aucun droit.
    this.context.selectCompany((event.target as HTMLSelectElement).value);
  }

  refresh(): void {
    this.context.refresh();
  }
}
