import { mapProfile } from './profile-api.mapper';

describe('mapProfile', () => {
  it('maps a complete profile without converting or normalizing values', () => {
    expect(mapProfile(completeDto())).toEqual({
      customerNumber: 'C-9007199254740993',
      firstName: 'Ada',
      lastName: 'Lovelace',
      email: 'Ada@Example.invalid',
      phone: '+41 00 000 00 00',
      address: 'Rue 1',
      postalCode: '1000',
      locality: 'Lausanne',
      country: 'CH',
    });
  });

  it('preserves nullable and partially missing address fields', () => {
    expect(
      mapProfile({
        ...completeDto(),
        customer_number: null,
        phone: null,
        postal_code: null,
        country: null,
      }),
    ).toEqual(
      jasmine.objectContaining({
        customerNumber: null,
        phone: null,
        address: 'Rue 1',
        postalCode: null,
        country: null,
      }),
    );
  });

  it('rejects invalid wire types, excessive lengths and unexpected fields', () => {
    for (const value of [
      null,
      { ...completeDto(), phone: 42 },
      { ...completeDto(), first_name: 'x'.repeat(101) },
      { ...completeDto(), password_hash: 'forbidden' },
      { ...completeDto(), country: undefined },
    ]) {
      expect(() => mapProfile(value)).toThrowError(TypeError);
    }
  });
});

function completeDto() {
  return {
    customer_number: 'C-9007199254740993',
    first_name: 'Ada',
    last_name: 'Lovelace',
    email: 'Ada@Example.invalid',
    phone: '+41 00 000 00 00',
    address: 'Rue 1',
    postal_code: '1000',
    locality: 'Lausanne',
    country: 'CH',
  };
}
