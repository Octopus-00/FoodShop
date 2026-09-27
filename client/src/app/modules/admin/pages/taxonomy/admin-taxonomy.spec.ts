import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { HttpErrorResponse } from '@angular/common/http';
import { BehaviorSubject, of, Subject, throwError } from 'rxjs';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';

import { AdminTaxonomyApiService } from '../../data-access/admin-taxonomy-api.service';
import {
  AdminCategory,
  AdminSubcategory,
} from '../../data-access/admin-taxonomy-api.models';
import { AdminTaxonomyPage } from './admin-taxonomy';

// Route streams and controlled API Subjects make audience changes, reordered responses and optimistic conflicts observable in a deterministic order.
describe('AdminTaxonomyPage', () => {
  let api: jasmine.SpyObj<AdminTaxonomyApiService>;
  let queryParams: BehaviorSubject<ReturnType<typeof convertToParamMap>>;

  beforeEach(() => {
    api = jasmine.createSpyObj<AdminTaxonomyApiService>('AdminTaxonomyApiService', [
      'listCategories',
      'createCategory',
      'updateCategory',
      'deleteCategory',
      'reorderCategories',
      'listSubcategories',
      'createSubcategory',
      'updateSubcategory',
      'deleteSubcategory',
      'reorderSubcategories',
    ]);
    api.listCategories.and.returnValue(of([]));
    api.listSubcategories.and.returnValue(of([]));
    queryParams = new BehaviorSubject(convertToParamMap({}));
    TestBed.configureTestingModule({
      imports: [AdminTaxonomyPage],
      providers: [
        provideRouter([]),
        { provide: ActivatedRoute, useValue: { queryParamMap: queryParams } },
        { provide: AdminTaxonomyApiService, useValue: api },
      ],
    });
  });

  it('exposes and switches the selected Catalogue audience through the existing URL state', fakeAsync(() => {
    const router = TestBed.inject(Router);
    const navigate = spyOn(router, 'navigate').and.resolveTo(true);
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();

    const options = () =>
      [...fixture.nativeElement.querySelectorAll('.audience-option')] as HTMLButtonElement[];
    expect(options().map((option) => option.textContent?.trim())).toEqual([
      'Particuliers',
      'Entreprises',
    ]);
    expect(options()[0].getAttribute('aria-pressed')).toBe('true');
    expect(options()[1].getAttribute('aria-pressed')).toBe('false');
    expect(options()[0].parentElement?.getAttribute('role')).toBe('group');
    expect(getComputedStyle(options()[0]).backgroundColor).toBe('rgb(49, 92, 69)');
    expect(getComputedStyle(options()[0]).color).toBe('rgb(255, 255, 255)');
    expect(getComputedStyle(options()[1]).backgroundColor).toBe('rgba(0, 0, 0, 0)');
    options()[1].focus();
    expect(document.activeElement).toBe(options()[1]);

    options()[1].click();
    expect(navigate).toHaveBeenCalledWith([], {
      relativeTo: TestBed.inject(ActivatedRoute),
      queryParams: { customer_type: 'COMPANY' },
      queryParamsHandling: 'merge',
    });
    queryParams.next(convertToParamMap({ customer_type: 'COMPANY' }));
    tick();
    fixture.detectChanges();
    expect(options()[0].getAttribute('aria-pressed')).toBe('false');
    expect(options()[1].getAttribute('aria-pressed')).toBe('true');
    expect(getComputedStyle(options()[1]).backgroundColor).toBe('rgb(49, 92, 69)');
    expect(getComputedStyle(options()[1]).color).toBe('rgb(255, 255, 255)');
    expect(api.listCategories).toHaveBeenCalledWith('COMPANY');
    expect(api.listSubcategories).toHaveBeenCalledWith('COMPANY');

    navigate.calls.reset();
    options()[0].click();
    expect(navigate).toHaveBeenCalledWith([], {
      relativeTo: TestBed.inject(ActivatedRoute),
      queryParams: { customer_type: 'INDIVIDUAL' },
      queryParamsHandling: 'merge',
    });
    queryParams.next(convertToParamMap({ customer_type: 'INDIVIDUAL' }));
    tick();
    fixture.detectChanges();
    expect(options()[0].getAttribute('aria-pressed')).toBe('true');
    expect(options()[1].getAttribute('aria-pressed')).toBe('false');
  }));

  it('waits for both resources before replacing loading with the empty state', () => {
    const categories = new Subject<AdminCategory[]>();
    const subcategories = new Subject<AdminSubcategory[]>();
    api.listCategories.and.returnValue(categories);
    api.listSubcategories.and.returnValue(subcategories);
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Chargement');
    categories.next([]);
    categories.complete();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Chargement');
    subcategories.next([]);
    subcategories.complete();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Aucune catégorie.');
  });

  it('preserves the API creation order for Categories and Subcategories', () => {
    api.listCategories.and.returnValue(of([category('1', 'B-Test', false), category('2', 'A-Test', true)]));
    api.listSubcategories.and.returnValue(
      of([
        subcategory('3', '1', 'B-Enfant', false),
        subcategory('4', '1', 'A-Enfant', true),
      ]),
    );
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    const headings = [...fixture.nativeElement.querySelectorAll('.category-card h2')] as HTMLElement[];
    expect(headings.map((heading) => heading.textContent?.trim())).toEqual(['B-Test', 'A-Test']);
    const subcategoryHeadings = [
      ...fixture.nativeElement.querySelectorAll('.subcategory-list h3'),
    ] as HTMLElement[];
    expect(subcategoryHeadings.map((heading) => heading.textContent?.trim())).toEqual([
      'B-Enfant',
      'A-Enfant',
    ]);
    expect(fixture.nativeElement.textContent).toContain('Active');
    expect(fixture.nativeElement.textContent).toContain('Inactive');
    expect(fixture.nativeElement.textContent).toContain('2 sous-catégorie(s)');

    fixture.componentInstance.load();
    expect(fixture.componentInstance.hierarchy().map((group) => group.category.name)).toEqual([
      'B-Test',
      'A-Test',
    ]);
  });

  it('keeps Category positions after create, rename, toggle and delete reloads', () => {
    const first = category('1', 'B-Test', true);
    const second = category('2', 'A-Test', true);
    const third = category('3', 'C-Test', true);
    api.listCategories.and.returnValue(of([first, second]));
    api.createCategory.and.returnValue(of(third));
    api.updateCategory.and.returnValue(of(first));
    api.deleteCategory.and.returnValue(of(undefined));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();

    api.listCategories.and.returnValue(of([first, second, third]));
    fixture.componentInstance.openCreateCategory();
    fixture.componentInstance.name.set(third.name);
    fixture.componentInstance.saveCategory();
    expect(fixture.componentInstance.hierarchy().map((group) => group.category.id)).toEqual([
      first.id,
      second.id,
      third.id,
    ]);

    const renamed = { ...first, name: 'Z-Test', updatedAt: 'renamed-version' };
    api.listCategories.and.returnValue(of([renamed, second, third]));
    fixture.componentInstance.openEditCategory(first);
    fixture.componentInstance.name.set(renamed.name);
    fixture.componentInstance.saveCategory();
    expect(fixture.componentInstance.hierarchy().map((group) => group.category.id)).toEqual([
      first.id,
      second.id,
      third.id,
    ]);

    api.listCategories.and.returnValue(of([{ ...renamed, active: false }, second, third]));
    fixture.componentInstance.toggleCategory(renamed);
    expect(fixture.componentInstance.hierarchy().map((group) => group.category.id)).toEqual([
      first.id,
      second.id,
      third.id,
    ]);

    api.listCategories.and.returnValue(of([renamed, third]));
    fixture.componentInstance.openDeleteCategory(second);
    fixture.componentInstance.deleteCategory();
    expect(fixture.componentInstance.hierarchy().map((group) => group.category.id)).toEqual([
      first.id,
      third.id,
    ]);
  });

  it('keeps Subcategory positions after create and edit reloads', () => {
    const parent = category('1', 'Parent', true);
    const first = subcategory('2', parent.id, 'B-Enfant', true);
    const second = subcategory('3', parent.id, 'A-Enfant', true);
    const third = subcategory('4', parent.id, 'C-Enfant', true);
    api.listCategories.and.returnValue(of([parent]));
    api.listSubcategories.and.returnValue(of([first, second]));
    api.createSubcategory.and.returnValue(of(third));
    api.updateSubcategory.and.returnValue(of(first));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();

    api.listSubcategories.and.returnValue(of([first, second, third]));
    fixture.componentInstance.openCreateSubcategory(parent);
    fixture.componentInstance.name.set(third.name);
    fixture.componentInstance.saveSubcategory();
    expect(fixture.componentInstance.hierarchy()[0].subcategories.map((item) => item.id)).toEqual([
      first.id,
      second.id,
      third.id,
    ]);

    const renamed = { ...first, name: 'Z-Enfant', updatedAt: 'renamed-version' };
    api.listSubcategories.and.returnValue(of([renamed, second, third]));
    fixture.componentInstance.openEditSubcategory(first);
    fixture.componentInstance.name.set(renamed.name);
    fixture.componentInstance.saveSubcategory();
    expect(fixture.componentInstance.hierarchy()[0].subcategories.map((item) => item.id)).toEqual([
      first.id,
      second.id,
      third.id,
    ]);
  });

  it('keeps Individual and Company Category orders isolated', () => {
    const individual = [category('1', 'B Individual', true), category('2', 'A Individual', true)];
    const company = [category('3', 'B Company', true), category('4', 'A Company', true)];
    api.listCategories.and.returnValue(of(individual));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    expect(fixture.componentInstance.hierarchy().map((group) => group.category.id)).toEqual(['1', '2']);

    api.listCategories.and.returnValue(of(company));
    fixture.componentInstance.audience.set('COMPANY');
    fixture.componentInstance.load();
    expect(api.listCategories).toHaveBeenCalledWith('COMPANY');
    expect(fixture.componentInstance.hierarchy().map((group) => group.category.id)).toEqual(['3', '4']);
  });

  it('creates a trimmed active Category once and reports success', () => {
    const pending = new Subject<AdminCategory>();
    api.createCategory.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openCreateCategory();
    fixture.componentInstance.name.set('  Fruits  ');
    fixture.componentInstance.saveCategory();
    fixture.componentInstance.saveCategory();
    expect(api.createCategory).toHaveBeenCalledOnceWith({ name: 'Fruits', active: true }, 'INDIVIDUAL');
    pending.next(category('9007199254740993', 'Fruits', true));
    pending.complete();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Catégorie ajoutée.');
  });

  it('validates a Category name and keeps input on duplicate or technical errors', () => {
    api.createCategory.and.returnValues(
      throwError(() => ({ error: { error: { code: 'category_name_exists' } } })),
      throwError(() => new Error('PRIVATE')),
    );
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openCreateCategory();
    fixture.componentInstance.name.set(' ');
    fixture.componentInstance.saveCategory();
    expect(api.createCategory).not.toHaveBeenCalled();
    fixture.componentInstance.name.set('Fruits');
    fixture.componentInstance.saveCategory();
    expect(fixture.componentInstance.validation()).toContain('existe déjà');
    fixture.componentInstance.saveCategory();
    expect(fixture.componentInstance.mode()).toBe('create-category');
    expect(fixture.componentInstance.name()).toBe('Fruits');
    expect(fixture.componentInstance.error()).not.toContain('PRIVATE');
  });

  it('counts the 255-character name limit in Unicode code points', () => {
    api.createCategory.and.returnValue(of(category('1', 'Emoji', true)));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openCreateCategory();
    fixture.componentInstance.name.set('😀'.repeat(255));
    fixture.componentInstance.saveCategory();
    expect(api.createCategory).toHaveBeenCalledTimes(1);
    fixture.componentInstance.openCreateCategory();
    fixture.componentInstance.name.set('😀'.repeat(256));
    fixture.componentInstance.saveCategory();
    expect(api.createCategory).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.validation()).toContain('255 caractères');
  });

  it('updates and toggles a Category with the exact opaque version', () => {
    const item = category('9007199254740993', 'Fruits', true);
    api.updateCategory.and.returnValue(of({ ...item, updatedAt: 'next-version' }));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openEditCategory(item);
    fixture.componentInstance.name.set('Fruits frais');
    fixture.componentInstance.saveCategory();
    expect(api.updateCategory).toHaveBeenCalledWith(item.id, {
      name: 'Fruits frais',
      active: true,
      expected_updated_at: 'opaque-version',
    }, 'INDIVIDUAL');
    fixture.componentInstance.toggleCategory(item);
    expect(api.updateCategory).toHaveBeenCalledWith(item.id, {
      name: 'Fruits',
      active: false,
      expected_updated_at: 'opaque-version',
    }, 'INDIVIDUAL');
  });

  it('deletes a Category once and explains an in-use conflict', () => {
    const pending = new Subject<void>();
    api.deleteCategory.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openDeleteCategory(category('1', 'Fruits', true));
    fixture.componentInstance.deleteCategory();
    fixture.componentInstance.deleteCategory();
    expect(api.deleteCategory).toHaveBeenCalledOnceWith('1', 'opaque-version', 'INDIVIDUAL');
    pending.error({ error: { error: { code: 'category_in_use' } } });
    expect(fixture.componentInstance.error()).toContain('contient encore des sous-catégories');
  });

  it('disables creation under an inactive Category with an explanation', () => {
    api.listCategories.and.returnValue(of([category('1', 'Fruits', false)]));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    const button = [...fixture.nativeElement.querySelectorAll('button')].find((candidate: HTMLButtonElement) =>
      candidate.textContent?.includes('Ajouter une sous-catégorie'),
    ) as HTMLButtonElement;
    expect(button.disabled).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain('Activez cette catégorie');
  });

  it('creates a Subcategory from its Category context once', () => {
    const parent = category('9007199254740993', 'Fruits', true);
    const pending = new Subject<AdminSubcategory>();
    api.listCategories.and.returnValue(of([parent]));
    api.createSubcategory.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openCreateSubcategory(parent);
    fixture.componentInstance.name.set(' Agrumes ');
    fixture.componentInstance.saveSubcategory();
    fixture.componentInstance.saveSubcategory();
    expect(api.createSubcategory).toHaveBeenCalledOnceWith({
      category_id: parent.id,
      name: 'Agrumes',
      active: true,
    }, 'INDIVIDUAL');
    pending.next(subcategory('9223372036854775807', parent.id, 'Agrumes', true));
    pending.complete();
  });

  it('moves and toggles a Subcategory without converting its bigint ID', () => {
    const source = category('9007199254740993', 'Fruits', true);
    const target = category('9007199254740994', 'Légumes', true);
    const item = subcategory('9223372036854775807', source.id, 'Agrumes', true);
    api.listCategories.and.returnValue(of([source, target]));
    api.updateSubcategory.and.returnValue(of(item));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openEditSubcategory(item);
    fixture.componentInstance.parentID.set(target.id);
    fixture.componentInstance.saveSubcategory();
    expect(api.updateSubcategory).toHaveBeenCalledWith(item.id, {
      category_id: target.id,
      name: 'Agrumes',
      active: true,
      expected_updated_at: 'opaque-version',
    }, 'INDIVIDUAL');
    fixture.componentInstance.toggleSubcategory(item);
    expect(api.updateSubcategory).toHaveBeenCalledWith(item.id, {
      category_id: source.id,
      name: 'Agrumes',
      active: false,
      expected_updated_at: 'opaque-version',
    }, 'INDIVIDUAL');
  });

  it('keeps an inactive historical parent available while editing', () => {
    const parent = category('1', 'Historique', false);
    const item = subcategory('2', parent.id, 'Ancienne', true);
    api.listCategories.and.returnValue(of([parent, category('3', 'Active', true)]));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openEditSubcategory(item);
    expect(fixture.componentInstance.availableParents().map((value) => value.id)).toContain(parent.id);
  });

  it('reports duplicate, inactive-parent and in-use move errors precisely', () => {
    const source = category('1', 'Fruits', true);
    const target = category('2', 'Légumes', true);
    const item = subcategory('3', source.id, 'Agrumes', true);
    api.listCategories.and.returnValue(of([source, target]));
    api.updateSubcategory.and.returnValues(
      throwError(() => ({ error: { error: { code: 'subcategory_name_exists' } } })),
      throwError(() => ({ error: { error: { code: 'parent_category_inactive' } } })),
      throwError(() => ({ error: { error: { code: 'subcategory_in_use' } } })),
    );
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openEditSubcategory(item);
    fixture.componentInstance.saveSubcategory();
    expect(fixture.componentInstance.validation()).toContain('existe déjà');
    fixture.componentInstance.saveSubcategory();
    expect(fixture.componentInstance.validation()).toContain('inactive');
    fixture.componentInstance.parentID.set(target.id);
    fixture.componentInstance.saveSubcategory();
    expect(fixture.componentInstance.error()).toContain('ne peut pas être déplacée');
  });

  it('deletes a Subcategory once and explains an in-use conflict', () => {
    const item = subcategory('2', '1', 'Agrumes', true);
    const pending = new Subject<void>();
    api.deleteSubcategory.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openDeleteSubcategory(item);
    fixture.componentInstance.deleteSubcategory();
    fixture.componentInstance.deleteSubcategory();
    expect(api.deleteSubcategory).toHaveBeenCalledOnceWith('2', 'opaque-version', 'INDIVIDUAL');
    pending.error({ error: { error: { code: 'subcategory_in_use' } } });
    expect(fixture.componentInstance.error()).toContain('un ou plusieurs produits');
  });

  it('reloads authoritative data after stale without replaying the mutation', () => {
    api.updateCategory.and.returnValue(
      throwError(() => ({ error: { error: { code: 'stale_category' } } })),
    );
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openEditCategory(category('1', 'Fruits', true));
    fixture.componentInstance.saveCategory();
    expect(api.updateCategory).toHaveBeenCalledTimes(1);
    expect(api.listCategories).toHaveBeenCalledTimes(2);
    expect(fixture.componentInstance.error()).toContain('données ont été rechargées');
  });

  it('ignores an older load that finishes after a newer load', () => {
    const oldCategories = new Subject<AdminCategory[]>();
    const oldSubcategories = new Subject<AdminSubcategory[]>();
    const newCategories = new Subject<AdminCategory[]>();
    const newSubcategories = new Subject<AdminSubcategory[]>();
    api.listCategories.and.returnValues(oldCategories, newCategories);
    api.listSubcategories.and.returnValues(oldSubcategories, newSubcategories);
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.load();
    newCategories.next([category('2', 'Nouveau', true)]);
    newCategories.complete();
    newSubcategories.next([]);
    newSubcategories.complete();
    oldCategories.next([category('1', 'Ancien', true)]);
    oldCategories.complete();
    oldSubcategories.next([]);
    oldSubcategories.complete();
    expect(fixture.componentInstance.categories()[0].name).toBe('Nouveau');
  });

  it('rejects an orphan response instead of rendering a partial hierarchy', () => {
    api.listCategories.and.returnValue(of([category('1', 'Fruits', true)]));
    api.listSubcategories.and.returnValue(of([subcategory('2', '9', 'Orpheline', true)]));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    expect(fixture.componentInstance.categories()).toEqual([]);
    expect(fixture.componentInstance.error()).toContain('Impossible de charger');
  });

  it('closes an accessible dialog with Escape and restores focus', async () => {
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('.page-header button') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('label[for="taxonomy-name"]')).not.toBeNull();
    expect(document.activeElement).toBe(
      fixture.nativeElement.querySelector('#taxonomy-name') as HTMLInputElement,
    );
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    fixture.detectChanges();
    await fixture.whenStable();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it('shows the active Catalogue as read-only context in the form dialog', async () => {
    queryParams.next(convertToParamMap({ customer_type: 'COMPANY' }));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openCreateCategory();
    fixture.detectChanges();
    await fixture.whenStable();

    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog.querySelector('.dialog-context')?.textContent).toContain('Entreprises');
    expect(dialog.querySelector('#taxonomy-parent')).toBeNull();
    expect((dialog.querySelector('#taxonomy-name') as HTMLInputElement).value).toBe('');
    expect(document.activeElement).toBe(dialog.querySelector('#taxonomy-name'));
    expect(dialog.querySelector('.dialog-actions button:last-child')?.textContent).toContain('Créer');
    expect(api.createCategory).not.toHaveBeenCalled();
  });

  it('starts a Subcategory with an empty name and retains its fixed parent without submitting it', async () => {
    const parent = category('1', 'ÉPICERIE', true);
    api.listCategories.and.returnValue(of([parent]));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    fixture.componentInstance.openCreateSubcategory(parent);
    fixture.detectChanges();

    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog.querySelector('.dialog-context')?.textContent).toContain('Particuliers');
    expect(dialog.querySelector('.dialog-parent')?.textContent).toContain('ÉPICERIE');
    expect((dialog.querySelector('#taxonomy-name') as HTMLInputElement).value).toBe('');
    expect(fixture.componentInstance.name()).toBe('');
    expect(fixture.componentInstance.parentID()).toBe(parent.id);
    expect(dialog.querySelector('#taxonomy-parent')).toBeNull();
    await fixture.whenStable();
    fixture.componentInstance.saveSubcategory();
    fixture.detectChanges();
    expect(fixture.componentInstance.validation()).toBe('Le nom est obligatoire.');
    expect(document.activeElement).toBe(dialog.querySelector('#taxonomy-name'));
    expect(api.createSubcategory).not.toHaveBeenCalled();
  });

  it('prefills only the edited Category or Subcategory name and retains the Subcategory parent', () => {
    const parent = category('1', 'ÉPICERIE', true);
    const child = subcategory('2', parent.id, 'Farines', true);
    api.listCategories.and.returnValue(of([parent]));
    api.listSubcategories.and.returnValue(of([child]));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();

    fixture.componentInstance.openEditCategory(parent);
    fixture.detectChanges();
    expect((fixture.nativeElement.querySelector('#taxonomy-name') as HTMLInputElement).value).toBe('ÉPICERIE');
    fixture.componentInstance.closeDialog();

    fixture.componentInstance.openEditSubcategory(child);
    fixture.detectChanges();
    expect((fixture.nativeElement.querySelector('#taxonomy-name') as HTMLInputElement).value).toBe('Farines');
    expect((fixture.nativeElement.querySelector('#taxonomy-parent') as HTMLSelectElement).value).toBe(parent.id);
    expect(fixture.componentInstance.parentID()).toBe(parent.id);
    expect(api.updateCategory).not.toHaveBeenCalled();
    expect(api.updateSubcategory).not.toHaveBeenCalled();
  });

  it('labels both delete confirmations and initially focuses Cancel', async () => {
    const parent = category('1', 'ÉPICERIE', true);
    const child = subcategory('2', parent.id, 'Farines', true);
    api.listCategories.and.returnValue(of([parent]));
    api.listSubcategories.and.returnValue(of([child]));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();

    for (const [open, descriptionID, resource] of [
      [() => fixture.componentInstance.openDeleteCategory(parent), 'delete-category-description', 'ÉPICERIE'],
      [() => fixture.componentInstance.openDeleteSubcategory(child), 'delete-subcategory-description', 'Farines'],
    ] as const) {
      open();
      fixture.detectChanges();
      await fixture.whenStable();
      const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
      expect(dialog.getAttribute('aria-describedby')).toBe(descriptionID);
      expect(dialog.querySelector(`#${descriptionID}`)?.textContent).toBeTruthy();
      expect(dialog.querySelector('.dialog-resource')?.textContent).toContain(resource);
      expect(document.activeElement).toBe(dialog.querySelector('.dialog-actions button:first-child'));
      expect(dialog.querySelector('.dialog-actions button:last-child')?.classList).toContain('dialog-danger');
      fixture.componentInstance.closeDialog();
      fixture.detectChanges();
    }
    expect(api.deleteCategory).not.toHaveBeenCalled();
    expect(api.deleteSubcategory).not.toHaveBeenCalled();
  });

  it('moves a Category up with the complete sequence and adopts the server order', () => {
    const a = category('1', 'A', true);
    const b = category('2', 'B inactive', false);
    const c = category('3', 'C', true);
    const pending = new Subject<AdminCategory[]>();
    api.listCategories.and.returnValue(of([a, b, c]));
    api.reorderCategories.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();

    fixture.componentInstance.moveCategory(c.id, -1);
    fixture.componentInstance.moveCategory(c.id, -1);
    expect(api.reorderCategories).toHaveBeenCalledOnceWith(['1', '3', '2'], 'INDIVIDUAL');
    expect(fixture.componentInstance.categories().map((item) => item.id)).toEqual(['1', '2', '3']);
    expect(fixture.componentInstance.busy()).toBeTrue();
    fixture.detectChanges();
    expect(
      [...fixture.nativeElement.querySelectorAll('button')].every(
        (button: HTMLButtonElement) => button.disabled,
      ),
    ).toBeTrue();

    pending.next([c, a, b]);
    pending.complete();
    fixture.detectChanges();
    expect(fixture.componentInstance.categories().map((item) => item.id)).toEqual(['3', '1', '2']);
    expect(fixture.componentInstance.message()).toContain('Ordre des catégories enregistré');
    expect(fixture.componentInstance.busy()).toBeFalse();
  });

  it('moves a Category down and exposes accessible disabled boundary controls', () => {
    const a = category('1', 'A', true);
    const b = category('2', 'B', true);
    const c = category('3', 'C', true);
    api.listCategories.and.returnValue(of([a, b, c]));
    api.reorderCategories.and.returnValue(of([b, a, c]));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();

    const upA = fixture.nativeElement.querySelector(
      'button[aria-label="Monter la catégorie A"]',
    ) as HTMLButtonElement;
    const downA = fixture.nativeElement.querySelector(
      'button[aria-label="Descendre la catégorie A"]',
    ) as HTMLButtonElement;
    const upB = fixture.nativeElement.querySelector(
      'button[aria-label="Monter la catégorie B"]',
    ) as HTMLButtonElement;
    const downB = fixture.nativeElement.querySelector(
      'button[aria-label="Descendre la catégorie B"]',
    ) as HTMLButtonElement;
    const upC = fixture.nativeElement.querySelector(
      'button[aria-label="Monter la catégorie C"]',
    ) as HTMLButtonElement;
    const downC = fixture.nativeElement.querySelector(
      'button[aria-label="Descendre la catégorie C"]',
    ) as HTMLButtonElement;
    expect(upA.disabled).toBeTrue();
    expect(downA.disabled).toBeFalse();
    expect(upB.disabled).toBeFalse();
    expect(downB.disabled).toBeFalse();
    expect(upC.disabled).toBeFalse();
    expect(downC.disabled).toBeTrue();
    expect(getComputedStyle(upA).backgroundColor).toBe('rgb(238, 238, 238)');
    expect(getComputedStyle(downC).opacity).toBe('0.5');
    expect(getComputedStyle(downA).backgroundColor).toBe('rgb(255, 255, 255)');
    expect(upA.getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
    expect(upA.querySelector('svg')?.getAttribute('aria-hidden')).toBe('true');
    downA.focus();
    upA.focus();
    expect(document.activeElement).toBe(downA);
    downA.click();
    fixture.detectChanges();
    expect(api.reorderCategories).toHaveBeenCalledOnceWith(['2', '1', '3'], 'INDIVIDUAL');
    expect(fixture.componentInstance.categories().map((item) => item.id)).toEqual(['2', '1', '3']);
    expect((document.activeElement as HTMLElement).getAttribute('aria-label')).toBe(
      'Descendre la catégorie A',
    );
  });

  it('disables both Company Category order actions for a single item', () => {
    queryParams.next(convertToParamMap({ customer_type: 'COMPANY' }));
    api.listCategories.and.returnValue(of([category('1', 'Seule', true)]));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    const buttons = [...fixture.nativeElement.querySelectorAll('.category-actions .order-button')] as HTMLButtonElement[];
    expect(buttons.length).toBe(2);
    expect(buttons.every((button) => button.disabled)).toBeTrue();
    expect(buttons.map((button) => button.getAttribute('aria-label'))).toEqual([
      'Monter la catégorie Seule',
      'Descendre la catégorie Seule',
    ]);
    expect(api.reorderCategories).not.toHaveBeenCalled();
  });

  it('reorders only siblings and adopts the authoritative Subcategory response', () => {
    const p1 = category('1', 'Parent 1', true);
    const p2 = category('2', 'Parent 2', true);
    const s1 = subcategory('11', p1.id, 'S1', true);
    const s2 = subcategory('12', p1.id, 'S2 inactive', false);
    const s3 = subcategory('13', p1.id, 'S3', true);
    const other = subcategory('21', p2.id, 'Other', true);
    api.listCategories.and.returnValue(of([p1, p2]));
    api.listSubcategories.and.returnValue(of([s1, s2, s3, other]));
    api.reorderSubcategories.and.returnValue(of([s3, s1, s2]));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();

    const upS1 = fixture.nativeElement.querySelector(
      'button[aria-label="Monter la sous-catégorie S1"]',
    ) as HTMLButtonElement;
    const downS1 = fixture.nativeElement.querySelector(
      'button[aria-label="Descendre la sous-catégorie S1"]',
    ) as HTMLButtonElement;
    const upS2 = fixture.nativeElement.querySelector(
      'button[aria-label="Monter la sous-catégorie S2 inactive"]',
    ) as HTMLButtonElement;
    const downS2 = fixture.nativeElement.querySelector(
      'button[aria-label="Descendre la sous-catégorie S2 inactive"]',
    ) as HTMLButtonElement;
    const upS3 = fixture.nativeElement.querySelector(
      'button[aria-label="Monter la sous-catégorie S3"]',
    ) as HTMLButtonElement;
    const downS3 = fixture.nativeElement.querySelector(
      'button[aria-label="Descendre la sous-catégorie S3"]',
    ) as HTMLButtonElement;
    const upOther = fixture.nativeElement.querySelector(
      'button[aria-label="Monter la sous-catégorie Other"]',
    ) as HTMLButtonElement;
    const downOther = fixture.nativeElement.querySelector(
      'button[aria-label="Descendre la sous-catégorie Other"]',
    ) as HTMLButtonElement;
    expect(upS1.disabled).toBeTrue();
    expect(downS1.disabled).toBeFalse();
    expect(upS2.disabled).toBeFalse();
    expect(downS2.disabled).toBeFalse();
    expect(upS3.disabled).toBeFalse();
    expect(downS3.disabled).toBeTrue();
    expect(upOther.disabled).toBeTrue();
    expect(downOther.disabled).toBeTrue();
    expect(getComputedStyle(upOther).backgroundColor).toBe('rgb(238, 238, 238)');

    fixture.componentInstance.moveSubcategory(p1.id, s3.id, -1);
    expect(api.reorderSubcategories).toHaveBeenCalledOnceWith(
      p1.id,
      ['11', '13', '12'],
      'INDIVIDUAL',
    );
    expect(fixture.componentInstance.hierarchy()[0].subcategories.map((item) => item.id)).toEqual([
      '13',
      '11',
      '12',
    ]);
    expect(fixture.componentInstance.hierarchy()[1].subcategories).toEqual([other]);
  });

  it('keeps the previous order after an error and allows retry', () => {
    const values = [category('1', 'A', true), category('2', 'B', true)];
    api.listCategories.and.returnValue(of(values));
    api.reorderCategories.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 500, error: { secret: 'SQL' } })),
      of([values[1], values[0]]),
    );
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();

    fixture.componentInstance.moveCategory('2', -1);
    expect(fixture.componentInstance.categories()).toEqual(values);
    expect(fixture.componentInstance.error()).toBe("Impossible de modifier l’ordre des catégories.");
    expect(fixture.componentInstance.error()).not.toContain('SQL');
    expect(fixture.componentInstance.busy()).toBeFalse();
    fixture.componentInstance.moveCategory('2', -1);
    expect(api.reorderCategories).toHaveBeenCalledTimes(2);
    expect(fixture.componentInstance.categories().map((item) => item.id)).toEqual(['2', '1']);
  });

  it('reloads both authoritative resources after a reorder conflict', () => {
    const before = [category('1', 'A', true), category('2', 'B', true)];
    const authoritative = [before[1], before[0]];
    api.listCategories.and.returnValues(of(before), of(authoritative));
    api.listSubcategories.and.returnValues(of([]), of([]));
    api.reorderCategories.and.returnValue(
      throwError(
        () =>
          new HttpErrorResponse({
            status: 409,
            error: { error: { code: 'category_order_conflict', message: 'SECRET' } },
          }),
      ),
    );
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();

    fixture.componentInstance.moveCategory('2', -1);
    expect(api.listCategories).toHaveBeenCalledTimes(2);
    expect(api.listSubcategories).toHaveBeenCalledTimes(2);
    expect(fixture.componentInstance.categories()).toEqual(authoritative);
    expect(fixture.componentInstance.error()).toContain('données ont été rechargées');
    expect(fixture.componentInstance.error()).not.toContain('SECRET');
  });

  it('uses responsive cards and lists without a wide table', () => {
    api.listCategories.and.returnValue(of([category('1', 'Fruits', true)]));
    api.listSubcategories.and.returnValue(of([subcategory('2', '1', 'Agrumes', true)]));
    const fixture = TestBed.createComponent(AdminTaxonomyPage);
    fixture.detectChanges();
    const card = fixture.nativeElement.querySelector('.category-card') as HTMLElement;
    expect(card.querySelector('.category-identity h2')?.textContent).toContain('Fruits');
    expect(card.querySelector('.subcategory-count')?.textContent).toContain('1 sous-catégorie');
    expect(card.querySelector('.category-context .order-actions')).not.toBeNull();
    expect(card.querySelector('.category-secondary .danger-action')?.textContent).toContain('Supprimer');
    expect(card.querySelector('.subcategory-list .subcategory-identity h3')?.textContent).toContain('Agrumes');
    expect(card.querySelector('.subcategory-actions .danger-action')?.textContent).toContain('Supprimer');
    expect(fixture.nativeElement.querySelector('table')).toBeNull();
  });
});

function category(id: string, name: string, active: boolean): AdminCategory {
  return { id, name, active, createdAt: 'opaque-created', updatedAt: 'opaque-version' };
}

function subcategory(
  id: string,
  categoryId: string,
  name: string,
  active: boolean,
): AdminSubcategory {
  return {
    id,
    categoryId,
    name,
    active,
    createdAt: 'opaque-created',
    updatedAt: 'opaque-version',
  };
}
