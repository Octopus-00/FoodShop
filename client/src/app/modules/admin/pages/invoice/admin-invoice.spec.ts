import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminInvoicesApiService } from '../../data-access/admin-invoices-api.service';
import { AdminInvoice } from '../../data-access/admin-invoices-api.models';
import { AdminInvoicePage, formatAdminInvoiceQuantity } from './admin-invoice';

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
    const { fixture } = setup({ ...invoice(), invoice_number: 'INV-20260917-PL1PAG', order_number: 'FS-20260917-R3FMGX', invoice_date: '2026-09-17' });
    const text = fixture.nativeElement.textContent;
    expect(text).toContain('FACTURE');
    expect(text).toContain('ADRESSE DE LIVRAISON');
    expect(text).toContain('INV-20260917-PL1PAG');
    expect(text).toContain('17.09.2026');
    expect(text).toContain('TOTAL TTC');
    expect(text).toContain('Générer le PDF');
    expect(text).not.toContain('Statut');
    const metadata = fixture.nativeElement.querySelector('header dl.invoice-metadata') as HTMLDListElement;
    const labels = Array.from(metadata.querySelectorAll('dt')).map((element) => element.textContent?.trim());
    const values = Array.from(metadata.querySelectorAll('dd')).map((element) => element.textContent?.trim());
    expect(labels).toEqual(['N° :', 'Date :', 'Commande :']);
    expect(values).toEqual(['INV-20260917-PL1PAG', '17.09.2026', 'FS-20260917-R3FMGX']);
  });

  it('formats PACKAGE_V2 quantities as integers and preserves LEGACY quantities', () => {
    for (const [quantity, expected] of [['3.000', '3'], ['4.000', '4'], ['2.000', '2'], ['6.000', '6']] as const) {
      expect(formatAdminInvoiceQuantity({ pricing_model: 'PACKAGE_V2', quantity })).toBe(expected);
    }
    expect(formatAdminInvoiceQuantity({ pricing_model: 'PACKAGE_V2', quantity: '3.500' })).toBe('3.500');
    expect(formatAdminInvoiceQuantity({ pricing_model: 'LEGACY', quantity: '1.500' })).toBe('1.500');
  });

  it('renders PACKAGE_V2 KG, COLIS, PIECE and BOUTEILLE without decimals while keeping LEGACY snapshots', () => {
    const base = invoice();
    const item = base.items[0];
    const { fixture } = setup({
      ...base,
      invoice_date: '2026-09-17',
      items: [
        { ...item, id: '1', product_reference: 'P166683', product_unit: 'KG', quantity: '3.000', pricing_model: 'PACKAGE_V2', unit_price_cents: '3200', total_ht_cents: '14400' },
        { ...item, id: '2', product_reference: 'P166684', product_unit: 'COLIS', quantity: '4.000', pricing_model: 'PACKAGE_V2', unit_price_cents: '2195', total_ht_cents: '8780' },
        { ...item, id: '3', product_reference: 'PIECE', product_unit: 'PIECE', quantity: '2.000', pricing_model: 'PACKAGE_V2' },
        { ...item, id: '4', product_reference: 'BOUTEILLE', product_unit: 'BOUTEILLE', quantity: '6.000', pricing_model: 'PACKAGE_V2' },
        { ...item, id: '5', product_reference: 'LEGACY', product_unit: 'KG', quantity: '1.500', pricing_model: 'LEGACY' },
      ],
      vat_summaries: [{ vat_rate: '2.60', taxable_base_exact_cents: '23180.000', taxable_base_cents: '23180', vat_amount_cents: '603' }],
      totals: { total_ht_cents: '23180', total_vat_cents: '603', cash_rounding_cents: '2', total_ttc_cents: '23785', credit_applied_cents: '0', amount_due_cents: '23785', total_ttc_rounding_policy: 'CASH_0_05' },
    });
    const rows = Array.from(fixture.nativeElement.querySelectorAll('tbody tr')) as HTMLElement[];
    expect(rows[0].textContent).toContain('3 KG');
    expect(rows[0].textContent).toContain('32.00 CHF');
    expect(rows[0].textContent).toContain('144.00 CHF');
    expect(rows[1].textContent).toContain('4 COLIS');
    expect(rows[1].textContent).toContain('21.95 CHF');
    expect(rows[1].textContent).toContain('87.80 CHF');
    expect(rows[2].textContent).toContain('2 PIECE');
    expect(rows[3].textContent).toContain('6 BOUTEILLE');
    expect(rows[4].textContent).toContain('1.500 KG');
    const text = fixture.nativeElement.textContent;
    expect(text).toContain('INV-20260908-A1B2C3');
    expect(text).toContain('17.09.2026');
    expect(text).toContain('231.80 CHF');
    expect(text).toContain('6.03 CHF');
    expect(text).toContain('+0.02 CHF');
    expect(text).toContain('237.85 CHF');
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
  return {id:'9',invoice_number:'INV-20260908-A1B2C3',order_id:'7',order_number:'FS-1',invoice_date:'2026-09-08',issued_at:'2026-09-07T22:30:00Z',seller:{legal_name:'FOODSHOP SARL',address:'Rue 1',postal_code:'1800',locality:'Vevey',country:'Suisse',uid:null,vat_number:null,email:'info@foodshop.ch',phone:'021',has_logo:false,logo_url:null},customer:{number:null,name:'Client',email:null,phone:null},billing_address:{address:'Rue 2',postal_code:'1000',locality:'Lausanne',country:'CH'},payment_mode:'DELIVERY',payment_status:'PENDING',items:[{id:'1',product_id:'2',product_reference:'REF',product_name:'Produit',product_detail:null,product_origin:null,product_unit:'KG',quantity:'1.000',unit_price_cents:'100',vat_rate:'8.10',line_ht_exact_cents:'100.000',total_ht_cents:'100',total_vat_cents:'8',total_ttc_cents:'108',pricing_model:'LEGACY'}],vat_summaries:[{vat_rate:'8.10',taxable_base_exact_cents:'100.000',taxable_base_cents:'100',vat_amount_cents:'8'}],totals:{total_ht_cents:'100',total_vat_cents:'8',cash_rounding_cents:'0',total_ttc_cents:'108',credit_applied_cents:'0',amount_due_cents:'108',total_ttc_rounding_policy:'CENT'},has_pdf:hasPdf,pdf_status:pdfStatus};
}
