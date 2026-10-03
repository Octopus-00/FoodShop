describe('FoodShop mascot SVG asset', () => {
  const mascotSha256 = 'e4a2b11cbb0a506a2424d64e3f37e364aaa78b70a7bf7050068984fe821205f3';

  async function loadPng(path: string) {
    const response = await fetch(path);
    expect(response.ok).toBeTrue();
    expect(response.headers.get('content-type')).toContain('image/png');
    const bitmap = await createImageBitmap(await response.blob());
    const canvas = document.createElement('canvas');
    canvas.width = bitmap.width;
    canvas.height = bitmap.height;
    const context = canvas.getContext('2d', { willReadFrequently: true });
    expect(context).not.toBeNull();
    context!.drawImage(bitmap, 0, 0);
    const pixels = context!.getImageData(0, 0, bitmap.width, bitmap.height).data;
    bitmap.close();
    return { width: canvas.width, height: canvas.height, pixels };
  }

  it('keeps the approved vector master byte-for-byte', async () => {
    const response = await fetch('/brand/mascot/foodshop-mascot.svg');
    expect(response.ok).toBeTrue();
    const digest = new Uint8Array(await crypto.subtle.digest('SHA-256', await response.arrayBuffer()));
    const sha256 = [...digest].map((byte) => byte.toString(16).padStart(2, '0')).join('');

    expect(sha256).toBe(mascotSha256);
  });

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

  it('publishes only the four approved PWA icon variants', async () => {
    const response = await fetch('/manifest.webmanifest');
    expect(response.ok).toBeTrue();
    expect(response.headers.get('content-type')).toContain('manifest');
    const manifest = await response.json();

    expect(manifest).toEqual(
      jasmine.objectContaining({
        id: '/',
        name: 'FoodShop',
        short_name: 'FoodShop',
        lang: 'fr-CH',
        start_url: '/fr/',
        scope: '/',
        display: 'standalone',
        background_color: '#fff8ed',
        theme_color: '#2f7442',
      }),
    );
    expect(manifest.icons).toEqual([
      { src: '/icons/pwa/icon-192.png', sizes: '192x192', type: 'image/png', purpose: 'any' },
      { src: '/icons/pwa/icon-512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
      {
        src: '/icons/pwa/icon-maskable-192.png',
        sizes: '192x192',
        type: 'image/png',
        purpose: 'maskable',
      },
      {
        src: '/icons/pwa/icon-maskable-512.png',
        sizes: '512x512',
        type: 'image/png',
        purpose: 'maskable',
      },
    ]);
  });

  for (const [path, size] of [
    ['/icons/pwa/icon-192.png', 192],
    ['/icons/pwa/icon-512.png', 512],
  ] as const) {
    it(`keeps the transparent mascot composition in ${size}x${size}`, async () => {
      const image = await loadPng(path);
      expect(image.width).toBe(size);
      expect(image.height).toBe(size);
      expect(image.pixels[3]).toBe(0);
    });
  }

  for (const [path, size] of [
    ['/icons/pwa/icon-maskable-192.png', 192],
    ['/icons/pwa/icon-maskable-512.png', 512],
  ] as const) {
    it(`keeps the ${size}x${size} maskable mascot opaque and inside the safe zone`, async () => {
      const image = await loadPng(path);
      expect(image.width).toBe(size);
      expect(image.height).toBe(size);

      const background = [255, 248, 237];
      const center = size / 2;
      const safeRadius = size * 0.4 + 1;
      let artworkPixels = 0;
      let furthestArtworkPixel = 0;
      for (let offset = 0; offset < image.pixels.length; offset += 4) {
        expect(image.pixels[offset + 3]).toBe(255);
        const differsFromBackground = background.some(
          (channel, index) => Math.abs(image.pixels[offset + index] - channel) > 4,
        );
        if (!differsFromBackground) continue;
        artworkPixels += 1;
        const pixel = offset / 4;
        const x = (pixel % size) + 0.5;
        const y = Math.floor(pixel / size) + 0.5;
        furthestArtworkPixel = Math.max(furthestArtworkPixel, Math.hypot(x - center, y - center));
      }

      expect(artworkPixels).toBeGreaterThan(size * size * 0.1);
      expect(furthestArtworkPixel).toBeLessThanOrEqual(safeRadius);
    });
  }

  it('provides an opaque Apple touch icon from the safe composition', async () => {
    const image = await loadPng('/apple-touch-icon.png');
    expect(image.width).toBe(180);
    expect(image.height).toBe(180);
    for (let offset = 3; offset < image.pixels.length; offset += 4) {
      expect(image.pixels[offset]).toBe(255);
    }
  });
});
