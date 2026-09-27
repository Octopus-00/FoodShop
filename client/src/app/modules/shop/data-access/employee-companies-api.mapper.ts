import { EmployeeCompany } from './employee-companies-api.models';

const CANONICAL_ID = /^[1-9][0-9]*$/;

export function employeeCompaniesFromDto(value: unknown): readonly EmployeeCompany[] {
  // Cette frontière conserve les BIGINT sous forme de chaînes et refuse les doublons avant que
  // la liste autorisée ne pilote une sélection de contexte.
  if (!isRecord(value) || !Array.isArray(value['items'])) {
    throw new TypeError('employee companies response is invalid');
  }
  const seen = new Set<string>();
  return Object.freeze(
    value['items'].map((candidate) => {
      if (!isRecord(candidate)) {
        throw new TypeError('employee company is invalid');
      }
      const id = candidate['company_id'];
      const name = candidate['name'];
      if (
        typeof id !== 'string' ||
        !CANONICAL_ID.test(id) ||
        typeof name !== 'string' ||
        name.length === 0 ||
        seen.has(id)
      ) {
        throw new TypeError('employee company is invalid');
      }
      seen.add(id);
      return Object.freeze({ companyId: id, name });
    }),
  );
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
