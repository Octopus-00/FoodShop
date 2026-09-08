import { mapAdminCreatedUserEnvelope } from './admin-users-api.mapper';

describe('mapAdminCreatedUserEnvelope', () => {
  const valid = () => ({ user: {
    id: '9007199254740993', customer_number: null, email: 'user@example.invalid',
    first_name: 'Alice', last_name: 'Exemple', phone: null, customer_type: 'INDIVIDUAL', role: 'ADMIN',
    address: null, postal_code: null, locality: null, country: null, active: true,
    created_at: '2026-09-08T12:00:00Z', updated_at: '2026-09-08T12:00:00Z',
  } });

  it('preserves an identifier above 2^53 as a string', () => {
    expect(mapAdminCreatedUserEnvelope(valid()).id).toBe('9007199254740993');
  });

  it('rejects malformed, unknown and company responses', () => {
    const unknown = valid();
    Object.assign(unknown.user, { password_hash: 'forbidden' });
    expect(() => mapAdminCreatedUserEnvelope(unknown)).toThrow();
    const company = valid();
    company.user.customer_type = 'COMPANY';
    expect(() => mapAdminCreatedUserEnvelope(company)).toThrow();
    const badID = valid();
    badID.user.id = '9007199254740993.0';
    expect(() => mapAdminCreatedUserEnvelope(badID)).toThrow();
  });
});
