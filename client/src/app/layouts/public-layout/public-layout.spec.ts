import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, RouterOutlet } from '@angular/router';

import { PublicLayout } from './public-layout';

@Component({
  template: '<p>Contenu public de test</p>',
})
class PublicContentStub {}

describe('PublicLayout', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [PublicLayout],
      providers: [provideRouter([{ path: '', component: PublicContentStub }])],
    }).compileComponents();
  });

  it('should create', () => {
    const fixture = TestBed.createComponent(PublicLayout);
    expect(fixture.componentInstance).toBeTruthy();
  });

  it('should provide a child router outlet and the public footer', () => {
    const fixture = TestBed.createComponent(PublicLayout);
    fixture.detectChanges();

    expect(fixture.debugElement.query(By.directive(RouterOutlet))).toBeTruthy();
    expect(fixture.nativeElement.querySelector('footer')).toBeTruthy();
  });
});
