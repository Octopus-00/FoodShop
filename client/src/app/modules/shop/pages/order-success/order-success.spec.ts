import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';

import { OrderSuccessPage } from './order-success';

describe('OrderSuccessPage', () => {
  afterEach(() => window.history.replaceState({}, ''));

  it('keeps the order number in the route so confirmation survives a refresh', async () => {
    window.history.replaceState(
      {
        confirmedOrderNumber: 'FS-20260907-ABC',
        confirmedOrderId: '9223372036854775807',
        totalTtcCents: '9223372036854775807',
      },
      '',
    );
    await TestBed.configureTestingModule({
      imports: [OrderSuccessPage],
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: { paramMap: convertToParamMap({ orderNumber: 'FS-20260907-ABC' }) },
          },
        },
      ],
    }).compileComponents();

    const fixture = TestBed.createComponent(OrderSuccessPage);
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Commande enregistrée');
    expect(fixture.nativeElement.textContent).toContain('FS-20260907-ABC');
    expect(fixture.nativeElement.textContent).toContain("CHF 92'233'720'368'547'758.07");
    expect(fixture.nativeElement.textContent).not.toContain('validée');
    const links = [...fixture.nativeElement.querySelectorAll('a')].map((link) => link.getAttribute('href'));
    expect(links).toContain('/shop/orders/9223372036854775807');
    expect(links).toContain('/shop/orders');
    expect(links).toContain('/shop');
  });

  it('never presents an arbitrary direct URL as a successful order', async () => {
    await TestBed.configureTestingModule({
      imports: [OrderSuccessPage],
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: { paramMap: convertToParamMap({ orderNumber: 'FS-20260907-REFRESH' }) },
          },
        },
      ],
    }).compileComponents();
    const fixture = TestBed.createComponent(OrderSuccessPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Confirmation indisponible');
    expect(fixture.nativeElement.textContent).not.toContain('Commande enregistrée');
    expect(fixture.nativeElement.textContent).not.toContain('FS-20260907-REFRESH');
    expect(fixture.nativeElement.textContent).not.toContain('Total définitif');
  });
});
