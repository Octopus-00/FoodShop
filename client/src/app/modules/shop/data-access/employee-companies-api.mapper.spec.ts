import { employeeCompaniesFromDto } from './employee-companies-api.mapper';

describe('employeeCompaniesFromDto', () => {
  it('preserves canonical BIGINT identifiers as strings', () => {
    expect(
      employeeCompaniesFromDto({
        items: [
          { company_id: '9007199254740993', name: 'Entreprise A' },
          { company_id: '9223372036854775807', name: 'Entreprise B' },
        ],
      }),
    ).toEqual([
      { companyId: '9007199254740993', name: 'Entreprise A' },
      { companyId: '9223372036854775807', name: 'Entreprise B' },
    ]);
  });

  it('accepts an empty list', () => {
    expect(employeeCompaniesFromDto({ items: [] })).toEqual([]);
  });

  it('rejects malformed, non-canonical and duplicate entries', () => {
    for (const value of [
      null,
      {},
      { items: null },
      { items: [{}] },
      { items: [{ company_id: 1, name: 'A' }] },
      { items: [{ company_id: '01', name: 'A' }] },
      { items: [{ company_id: '1', name: '' }] },
      {
        items: [
          { company_id: '1', name: 'A' },
          { company_id: '1', name: 'A bis' },
        ],
      },
    ]) {
      expect(() => employeeCompaniesFromDto(value)).toThrowError(TypeError);
    }
  });
});
