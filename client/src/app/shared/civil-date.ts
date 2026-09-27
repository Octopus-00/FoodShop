/** Formate une date civile YYYY-MM-DD sans conversion Date ni décalage de fuseau horaire. */
export function formatCivilDate(value: string): string {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (match === null) throw new TypeError('civil date is invalid');

  const [, yearText, monthText, dayText] = match;
  const year = Number(yearText);
  const month = Number(monthText);
  const day = Number(dayText);
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];

  if (year < 1 || month < 1 || month > 12 || day < 1 || day > days[month - 1]) {
    throw new TypeError('civil date is invalid');
  }
  return `${dayText}.${monthText}.${yearText}`;
}
