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

  it('keeps Contact in the existing footer section as an accessible route link', () => {
    const fixture = TestBed.createComponent(PublicLayout);
    fixture.detectChanges();
    const links = [...fixture.nativeElement.querySelectorAll('footer a')] as HTMLAnchorElement[];
    const contact = links.find((link) => link.textContent?.trim() === 'Contact');

    expect(contact).toBeTruthy();
    expect(contact?.getAttribute('href')).toBe('/contact');
    expect(fixture.nativeElement.querySelectorAll('.footer-content > section').length).toBe(3);
  });
});
