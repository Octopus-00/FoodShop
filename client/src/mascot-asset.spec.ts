describe('FoodShop mascot SVG asset', () => {
  it('serves a responsive SVG with independently grouped head, leaves and face', async () => {
    const response = await fetch('/brand/mascot/foodshop-mascot.svg');
    expect(response.ok).toBeTrue();
    expect(response.headers.get('content-type')).toContain('image/svg+xml');

    const document = new DOMParser().parseFromString(await response.text(), 'image/svg+xml');
    expect(document.querySelector('parsererror')).toBeNull();
    const root = document.documentElement;
    expect(root.localName).toBe('svg');
    expect(root.getAttribute('viewBox')).toBe('0 0 512 512');
    expect(root.hasAttribute('width')).toBeFalse();
    expect(root.hasAttribute('height')).toBeFalse();

    const ids = [...root.querySelectorAll('[id]')].map((element) => element.id);
    expect(new Set(ids).size).toBe(ids.length);
    expect(ids.every((id) => id.startsWith('mascot-'))).toBeTrue();
    for (const id of ['mascot-shadow', 'mascot-body', 'mascot-bag', 'mascot-arm']) {
      expect(ids).toContain(id);
    }
    expect(ids.filter((id) => id === 'mascot-head').length).toBe(1);
    const head = root.querySelector('#mascot-head');
    expect(head).not.toBeNull();
    expect(head?.querySelector('#mascot-leaves')).not.toBeNull();
    expect(head?.querySelector('#mascot-face')).not.toBeNull();
    expect(head?.querySelector('#mascot-body, #mascot-bag')).toBeNull();
  });

  it('contains no script, raster image, external reference or event handler', async () => {
    const response = await fetch('/brand/mascot/foodshop-mascot.svg');
    expect(response.ok).toBeTrue();
    const source = await response.text();
    const document = new DOMParser().parseFromString(source, 'image/svg+xml');

    expect(
      document.querySelector('script, foreignObject, image, iframe, animate, animateTransform, set'),
    ).toBeNull();
    for (const element of [...document.querySelectorAll('*')]) {
      for (const attribute of [...element.attributes]) {
        expect(attribute.localName).not.toMatch(/^on/i);
        expect(attribute.localName).not.toBe('href');
        if (attribute.name !== 'xmlns') {
          expect(attribute.value).not.toMatch(/(?:javascript:|data:|https?:\/\/)/i);
        }
      }
    }
    expect(source).not.toMatch(/(?:@import|font-family|url\()/i);
  });
});
