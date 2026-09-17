import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminInvoicesApiService } from '../../data-access/admin-invoices-api.service';
import { AdminInvoice } from '../../data-access/admin-invoices-api.models';
import { AdminInvoicePage } from './admin-invoice';

describe('AdminInvoicePage', () => {
  function setup(value = invoice()) {
    const api = jasmine.createSpyObj('AdminInvoicesApiService', ['getByOrder', 'generatePdf', 'pdfUrl']);
    api.getByOrder.and.returnValue(of(value));
    api.pdfUrl.and.returnValue('/admin/orders/7/invoice/pdf');
    TestBed.configureTestingModule({
      imports: [AdminInvoicePage],
      providers: [
        provideRouter([]),
        { provide: AdminInvoicesApiService, useValue: api },
        { provide: ActivatedRoute, useValue: { snapshot: { paramMap: { get: () => '7' } } } },
      ],
    });
    const fixture = TestBed.createComponent(AdminInvoicePage);
    fixture.detectChanges();
    return { fixture, api };
  }

  it('renders the validated invoice layout without a status field and proposes generation', () => {
    const { fixture } = setup({ ...invoice(), invoice_date: '2026-09-17' });
    const text = fixture.nativeElement.textContent;
    expect(text).toContain('FACTURE');
    expect(text).toContain('ADRESSE DE LIVRAISON');
    expect(text).toContain('INV-20260908-A1B2C3');
    expect(text).toContain('17.09.2026');
    expect(text).toContain('TOTAL TTC');
    expect(text).toContain('Générer le PDF');
    expect(text).not.toContain('Statut');
  });

  for (const [name, credit, due, expectedCredit, expectedDue] of [
    ['zero', '0', '1000', null, '10.00 CHF'],
    ['partial', '103', '897', '-1.03 CHF', '8.97 CHF'],
    ['full', '1000', '0', '-10.00 CHF', '0.00 CHF'],
  ] as const) {
    it(`renders a ${name} credit settlement from persisted totals`, () => {
      const base = invoice();
      const { fixture } = setup({
        ...base,
        totals: { ...base.totals, total_ttc_cents: '1000', credit_applied_cents: credit, amount_due_cents: due },
      });
      const applied = fixture.nativeElement.querySelector('.credit-applied') as HTMLElement | null;
      const amountDue = fixture.nativeElement.querySelector('.amount-due') as HTMLElement;
      if (expectedCredit === null) expect(applied).toBeNull();
      else expect(applied?.textContent).toContain(expectedCredit);
      expect(amountDue.textContent).toContain(expectedDue);
    });
  }

  it('prevents a double submit, refreshes metadata and exposes an accessible download link', () => {
    const pending = new Subject<{ has_pdf: boolean }>();
    const { fixture, api } = setup();
    api.generatePdf.and.returnValue(pending);
    const button: HTMLButtonElement = fixture.nativeElement.querySelector('button');
    button.click();
    fixture.detectChanges();
    button.click();
    expect(api.generatePdf).toHaveBeenCalledTimes(1);
    expect(button.disabled).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain('Génération…');
    api.getByOrder.and.returnValue(of(invoice(true)));
    pending.next({ has_pdf: true });
    pending.complete();
    fixture.detectChanges();
    expect(api.getByOrder).toHaveBeenCalledTimes(2);
    const link: HTMLAnchorElement = fixture.nativeElement.querySelector('.pdf-actions a');
    expect(link.getAttribute('href')).toBe('/admin/orders/7/invoice/pdf');
    expect(link.getAttribute('aria-label')).toBe('Télécharger la facture INV-20260908-A1B2C3 en PDF');
    expect(fixture.nativeElement.textContent).toContain('PDF de la facture généré.');
  });

  it('shows a controlled generation error and enables retry', () => {
    const { fixture, api } = setup();
    api.generatePdf.and.returnValue(throwError(() => ({ status: 500 })));
    fixture.nativeElement.querySelector('button').click();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role=alert]').textContent).toContain('Impossible de générer le PDF de la facture. Réessayez.');
    expect(fixture.nativeElement.querySelector('button').disabled).toBeFalse();
  });

  it('explains that a Company Packaging PDF is unavailable before delivery', () => {
    const { fixture, api } = setup(invoice(false, 'NOT_READY'));
    expect(fixture.nativeElement.textContent).toContain('La facture PDF sera disponible après la livraison.');
    expect(fixture.nativeElement.querySelector('.pdf-actions button')).toBeNull();
    expect(api.generatePdf).not.toHaveBeenCalled();
  });

  for (const [policy, delta, label] of [
    ['CASH_0_05', '2', '+0.02 CHF'],
    ['CASH_0_05', '-2', '-0.02 CHF'],
    ['CASH_0_05', '0', null],
    ['CENT', '0', null],
  ] as const) {
    it(`renders rounding policy ${policy} with delta ${delta}`, () => {
      const base = invoice();
      const { fixture } = setup({ ...base, totals: { ...base.totals, total_ttc_rounding_policy: policy, cash_rounding_cents: delta } });
      const rounding = fixture.nativeElement.querySelector('.cash-rounding') as HTMLElement | null;
      if (label === null) {
        expect(rounding).toBeNull();
      } else {
        expect(rounding?.textContent).toContain(label);
      }
      fixture.destroy();
    });
  }
});

function invoice(hasPdf = false, pdfStatus: AdminInvoice['pdf_status'] = hasPdf ? 'AVAILABLE' : 'READY_TO_GENERATE'): AdminInvoice {
  return {id:'9',invoice_number:'INV-20260908-A1B2C3',order_id:'7',order_number:'FS-1',invoice_date:'2026-09-08',issued_at:'2026-09-07T22:30:00Z',seller:{legal_name:'FOODSHOP SARL',address:'Rue 1',postal_code:'1800',locality:'Vevey',country:'Suisse',uid:null,vat_number:null,email:'info@foodshop.ch',phone:'021',has_logo:false,logo_url:null},customer:{number:null,name:'Client',email:null,phone:null},billing_address:{address:'Rue 2',postal_code:'1000',locality:'Lausanne',country:'CH'},payment_mode:'DELIVERY',payment_status:'PENDING',items:[{id:'1',product_id:'2',product_reference:'REF',product_name:'Produit',product_detail:null,product_origin:null,product_unit:'KG',quantity:'1.000',unit_price_cents:'100',vat_rate:'8.10',line_ht_exact_cents:'100.000',total_ht_cents:'100',total_vat_cents:'8',total_ttc_cents:'108'}],vat_summaries:[{vat_rate:'8.10',taxable_base_exact_cents:'100.000',taxable_base_cents:'100',vat_amount_cents:'8'}],totals:{total_ht_cents:'100',total_vat_cents:'8',cash_rounding_cents:'0',total_ttc_cents:'108',credit_applied_cents:'0',amount_due_cents:'108',total_ttc_rounding_policy:'CENT'},has_pdf:hasPdf,pdf_status:pdfStatus};
}
