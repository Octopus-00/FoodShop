export function readCookieValue(cookieHeader: string, name: string): string | null {
  let value: string | null = null;

  for (const part of cookieHeader.split(';')) {
    const separator = part.indexOf('=');
    if (separator < 0) {
      continue;
    }

    const cookieName = part.slice(0, separator).trim();
    if (cookieName === name) {
      if (value !== null) {
        return null;
      }
      value = part.slice(separator + 1);
    }
  }

  return value;
}
