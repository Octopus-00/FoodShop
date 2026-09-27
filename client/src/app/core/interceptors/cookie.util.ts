/**
 * Lit exactement une occurrence d'un cookie accessible à JavaScript. Un cookie
 * de session HttpOnly n'apparaît pas dans cette chaîne ; cet utilitaire sert au
 * token CSRF lisible que le frontend doit recopier dans un header.
 */
export function readCookieValue(cookieHeader: string, name: string): string | null {
  let value: string | null = null;

  for (const part of cookieHeader.split(';')) {
    const separator = part.indexOf('=');
    if (separator < 0) {
      continue;
    }

    const cookieName = part.slice(0, separator).trim();
    if (cookieName === name) {
      // Un doublon ambigu est refusé plutôt que de choisir arbitrairement une valeur.
      if (value !== null) {
        return null;
      }
      value = part.slice(separator + 1);
    }
  }

  return value;
}
