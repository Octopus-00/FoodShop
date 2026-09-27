import { TestBed } from '@angular/core/testing';

import { FoodShopMascotComponent } from './foodshop-mascot';

// The animation fixture separates normal motion from reduced-motion behavior while keeping timer-driven transitions deterministic.
describe('FoodShopMascotComponent', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({ imports: [FoodShopMascotComponent] }).compileComponents();
  });

  it('uses the single local SVG asset and exposes a named native button', () => {
    const fixture = TestBed.createComponent(FoodShopMascotComponent);
    fixture.detectChanges();
    const button = fixture.nativeElement.querySelector('button') as HTMLButtonElement;
    const svg = button.querySelector('svg') as SVGSVGElement;
    const uses = [...svg.querySelectorAll('use')];

    expect(button.type).toBe('button');
    expect(button.getAttribute('aria-label')).toBe('Faire saluer la mascotte FoodShop');
    expect(svg.getAttribute('aria-hidden')).toBe('true');
    expect(svg.getAttribute('viewBox')).toBe('0 0 512 512');
    expect(uses.map((use) => use.getAttribute('href'))).toEqual(
      ['shadow', 'body', 'bag', 'head', 'arm'].map(
        (part) => `/brand/mascot/foodshop-mascot.svg#mascot-${part}`,
      ),
    );
    expect(svg.querySelector('g.mascot-head use')?.getAttribute('href')).toBe(
      '/brand/mascot/foodshop-mascot.svg#mascot-head',
    );
  });

  it('ignores overlapping activations and can replay after animationend', () => {
    const fixture = TestBed.createComponent(FoodShopMascotComponent);
    fixture.detectChanges();
    const button = fixture.nativeElement.querySelector('button') as HTMLButtonElement;
    const head = button.querySelector('.mascot-head') as SVGGElement;
    const set = spyOn(fixture.componentInstance.shaking, 'set').and.callThrough();

    button.click();
    fixture.detectChanges();
    expect(head.classList.contains('shaking')).toBeTrue();
    button.click();
    expect(set).toHaveBeenCalledTimes(1);

    head.dispatchEvent(new Event('animationend'));
    fixture.detectChanges();
    expect(head.classList.contains('shaking')).toBeFalse();
    button.click();
    fixture.detectChanges();
    expect(head.classList.contains('shaking')).toBeTrue();
    expect(set).toHaveBeenCalledTimes(3);
  });

  it('animates once on hover-capable devices and suppresses motion when requested', () => {
    const fixture = TestBed.createComponent(FoodShopMascotComponent);
    fixture.detectChanges();
    const button = fixture.nativeElement.querySelector('button') as HTMLButtonElement;
    const hover = spyOn(window, 'matchMedia').and.callFake(
      (query) => ({ matches: query === '(hover: hover)' }) as MediaQueryList,
    );

    button.dispatchEvent(new MouseEvent('mouseenter'));
    fixture.detectChanges();
    expect(fixture.componentInstance.shaking()).toBeTrue();
    expect(hover).toHaveBeenCalledWith('(hover: hover)');

    fixture.componentInstance.finishShake();
    hover.and.callFake(
      (query) => ({ matches: query === '(prefers-reduced-motion: reduce)' }) as MediaQueryList,
    );
    button.click();
    fixture.detectChanges();
    expect(fixture.componentInstance.shaking()).toBeFalse();
    button.focus();
    expect(document.activeElement).toBe(button);
  });
});
