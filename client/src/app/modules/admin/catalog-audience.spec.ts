import { catalogAudience, catalogAudienceLabel } from './catalog-audience';

describe('catalog audience', () => {
  it('accepts the two supported audience values', () => {
    expect(catalogAudience('INDIVIDUAL')).toBe('INDIVIDUAL');
    expect(catalogAudience('COMPANY')).toBe('COMPANY');
  });

  it('uses Individual as the deterministic URL fallback', () => {
    expect(catalogAudience(null)).toBe('INDIVIDUAL');
    expect(catalogAudience('UNKNOWN')).toBe('INDIVIDUAL');
  });

  it('provides textual labels for both audiences', () => {
    expect(catalogAudienceLabel('INDIVIDUAL')).toBe('Particuliers');
    expect(catalogAudienceLabel('COMPANY')).toBe('Entreprises');
  });
});
