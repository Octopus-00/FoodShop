// exceptionDate est une date civile ; updatedAt est un timestamp utilisé pour la concurrence optimiste.
export interface DeliveryException {
  id: string;
  exceptionDate: string;
  available: boolean;
  reason: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface DeliveryExceptionList { items: DeliveryException[]; }
export interface CreateDeliveryExceptionRequest { exception_date: string; available: boolean; reason: string | null; }
export interface UpdateDeliveryExceptionRequest extends CreateDeliveryExceptionRequest { expected_updated_at: string; }

export function mapDeliveryExceptionList(value: unknown): DeliveryExceptionList {
  const root = exactObject(value, ['items']);
  if (!Array.isArray(root['items'])) throw new Error('Invalid delivery exception list');
  const items = root['items'].map(mapDeliveryException);
  for (let index = 1; index < items.length; index++) {
    const previous = items[index - 1];
    const current = items[index];
    if (previous.exceptionDate > current.exceptionDate ||
      (previous.exceptionDate === current.exceptionDate && compareCanonicalIDs(previous.id, current.id) >= 0)) {
      throw new Error('Invalid delivery exception order');
    }
  }
  return { items };
}

/** Refuse une réponse partielle ou mal typée avant qu'elle n'atteigne le dialogue d'édition. */
export function mapDeliveryException(value: unknown): DeliveryException {
  const root = exactObject(value, ['id','exception_date','available','reason','created_at','updated_at']);
  if (!isCanonicalID(root['id']) || !isCivilDate(root['exception_date']) || typeof root['available'] !== 'boolean' ||
      (root['reason'] !== null && typeof root['reason'] !== 'string') ||
      typeof root['created_at'] !== 'string' || !isRFC3339(root['created_at']) ||
      typeof root['updated_at'] !== 'string' || root['updated_at'].length === 0) {
    throw new Error('Invalid delivery exception');
  }
  return { id:root['id'], exceptionDate:root['exception_date'], available:root['available'], reason:root['reason'], createdAt:root['created_at'], updatedAt:root['updated_at'] };
}

export function deliveryExceptionValidation(date: string, reason: string): string | null {
  if (!isCivilDate(date)) return 'Saisissez une date valide au format AAAA-MM-JJ.';
  if ([...reason.trim()].length > 500) return 'Le motif ne peut pas dépasser 500 caractères.';
  return null;
}

export function normalizedReason(reason: string): string | null { const value=reason.trim(); return value === '' ? null : value; }

function exactObject(value: unknown, keys: string[]): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) throw new Error('Invalid object');
  const record=value as Record<string,unknown>;const actual=Object.keys(record).sort();const expected=[...keys].sort();
  if(actual.length!==expected.length||actual.some((key,index)=>key!==expected[index]))throw new Error('Invalid keys');return record;
}
function isCanonicalID(value:unknown):value is string{return typeof value==='string'&&/^[1-9][0-9]*$/.test(value)&&BigInt(value)<=9223372036854775807n;}
function compareCanonicalIDs(left:string,right:string):number{return left.length===right.length?(left<right?-1:left>right?1:0):left.length-right.length;}
function isCivilDate(value:unknown):value is string{if(typeof value!=='string'||!/^[0-9]{4}-[0-9]{2}-[0-9]{2}$/.test(value))return false;const [year,month,day]=value.split('-').map((part)=>+part);const leap=year%4===0&&(year%100!==0||year%400===0);const days=[31,leap?29:28,31,30,31,30,31,31,30,31,30,31];return year>=1&&month>=1&&month<=12&&day>=1&&day<=days[month-1];}
function isRFC3339(value:string):boolean{if(!/^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]+)?(?:Z|[+-][0-9]{2}:[0-9]{2})$/.test(value))return false;const instant=Date.parse(value);return instant===instant;}
