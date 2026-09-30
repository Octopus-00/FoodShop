export const translation = {
  common: {
    language: {
      fr: 'Französisch', de: 'Deutsch', it: 'Italienisch', en: 'Englisch',
      selectorLabel: 'Sprache', changingLabel: 'Sprache wird geändert…',
      changeFailed: 'Die Sprache konnte nicht geändert werden.',
    },
    test: 'Mehrsprachige Grundlage aktiv.',
  },
  public: {
    wordmarkAria: 'FoodShop, Startseite',
    nav: { ariaLabel: 'Hauptnavigation', home: 'Startseite', contact: 'Kontakt', login: 'Anmelden' },
    footer: {
      contact: 'Kontakt', country: 'Schweiz', about: 'Über uns', information: 'Informationen',
      terms: 'Allgemeine Geschäftsbedingungen', privacy: 'Datenschutz', legal: 'Impressum',
    },
  },
  home: {
    delivery: {
      title: 'Bestellung und Lieferung', ordered: 'Heute', today: 'bestellt', delivered: 'Morgen',
      tomorrow: 'geliefert', remaining: 'Noch', deliveredTomorrow: 'bis zur Lieferung morgen',
    },
    hero: {
      eyebrow: 'Willkommen bei FoodShop', title: 'Ihr Lebensmittelgeschäft', emphasis: 'online.',
      description: 'Durchstöbern Sie den Katalog, stellen Sie Ihren Warenkorb zusammen und bestellen Sie über Ihren FoodShop-Bereich.',
      login: 'ANMELDEN', contact: 'KONTAKTIEREN', note: 'Ihr Einkauf beginnt hier.',
      artOne: 'Einfach gut.', artTwo: 'In Ihrem Tempo.',
    },
    why: {
      eyebrow: 'Das Wesentliche, ganz unkompliziert', title: 'Warum FoodShop?',
      onlineTitle: 'Online bestellen', onlineBody: 'Wählen Sie Ihre Produkte und bestellen Sie über Ihren persönlichen Bereich.',
      catalogTitle: 'Übersichtlicher Katalog', catalogBody: 'Finden Sie Produkte in leicht zugänglichen Kategorien.',
      trackingTitle: 'Bestellungen verfolgen', trackingBody: 'Sehen Sie Ihre Bestellungen in Ihrem FoodShop-Konto ein.',
    },
    how: {
      eyebrow: 'In wenigen Schritten zum Ziel', title: 'Wie funktioniert es?',
      introduction: 'Ein klarer Ablauf von der Auswahl bis zur Bestellung.',
      loginTitle: 'Melden Sie sich an', loginBody: 'Öffnen Sie Ihren FoodShop-Bereich.',
      catalogTitle: 'Katalog durchsuchen', catalogBody: 'Entdecken Sie unsere Produktwelten.',
      cartTitle: 'Warenkorb zusammenstellen', cartBody: 'Wählen Sie aus, was Sie benötigen.',
      orderTitle: 'Bestellung aufgeben', orderBody: 'Danach finden Sie sie in Ihrem Bereich wieder.',
    },
    universes: {
      eyebrow: 'Alles für Ihren Warenkorb', title: 'Unsere Produktwelten',
      introduction: 'Produktkategorien für Ihren täglichen Einkauf.', shop: 'ZUM SHOP',
      grocery: 'Lebensmittel', produce: 'Obst + Gemüse', drinks: 'Getränke', dairy: 'Milchprodukte',
      butcher: 'Metzgerei', cleaning: 'Haushalt & Reinigung',
    },
    service: {
      eyebrow: 'Ihr persönlicher Bereich', title: 'FoodShop für Ihren täglichen Einkauf.',
      description: 'Für Privatpersonen und Unternehmen. Durchstöbern Sie den Katalog, bestellen Sie und verfolgen Sie alles an einem Ort.',
      contact: 'Eine Frage? Kontaktieren Sie uns',
    },
    final: {
      eyebrow: 'Jetzt sind Sie dran', title: 'Bereit, FoodShop zu entdecken?',
      description: 'Ihr persönlicher Bereich wartet auf Sie.', login: 'ANMELDEN', contact: 'KONTAKTIEREN',
    },
  },
  auth: {
    common: { login: 'Anmelden', backToLogin: 'Zurück zur Anmeldung' },
    login: {
      title: 'Bei Ihrem Konto anmelden', emailLabel: 'E-Mail-Adresse', passwordLabel: 'Passwort',
      forgot: 'Passwort vergessen?', submitting: 'ANMELDUNG…', submit: 'ANMELDEN',
    },
    forgotPassword: {
      title: 'Passwort vergessen', emailLabel: 'E-Mail-Adresse', submitting: 'VERSAND…',
      submit: 'LINK SENDEN', success: 'Wenn ein Konto zu dieser Adresse existiert, wurde ein Link gesendet.',
      error: 'Der Link konnte nicht gesendet werden. Versuchen Sie es erneut.',
    },
    password: {
      setTitle: 'Passwort festlegen', resetTitle: 'Passwort zurücksetzen',
      instructions: 'Verwenden Sie den Link aus der E-Mail.', newPasswordLabel: 'Neues Passwort',
      confirmationLabel: 'Bestätigung', submitting: 'SPEICHERN…', submit: 'PASSWORT SPEICHERN',
      setSuccess: 'Ihr Passwort wurde festgelegt.', resetSuccess: 'Ihr Passwort wurde zurückgesetzt.',
    },
    validation: {
      emailRequired: 'Die E-Mail-Adresse ist erforderlich.', emailInvalid: 'Geben Sie eine gültige E-Mail-Adresse ein.',
      passwordRequired: 'Das Passwort ist erforderlich.', passwordTooShort: 'Das Passwort muss mindestens 8 Zeichen umfassen.',
      passwordTooLong: 'Das Passwort darf höchstens 1024 UTF-8-Bytes umfassen.',
      passwordMismatch: 'Die Passwörter stimmen nicht überein.',
    },
    feedback: {
      sessionExpired: 'Ihre Sitzung ist abgelaufen. Melden Sie sich erneut an.',
      invalidCredentials: 'E-Mail-Adresse oder Passwort ist falsch.',
      invalidRequest: 'Die Anmeldung war nicht möglich. Prüfen Sie Ihre Angaben.',
      unavailable: 'Der Dienst ist vorübergehend nicht verfügbar. Versuchen Sie es später erneut.',
      navigationUnavailable: 'Die Anmeldung war erfolgreich, aber die Navigation ist nicht verfügbar.',
      invalidOrExpiredToken: 'Dieser Link ist ungültig oder abgelaufen.',
      invalidPassword: 'Das Passwort muss mindestens 8 Zeichen umfassen.',
    },
  },
  format: {
    unit: {
      piece: { one: 'Stück', other: 'Stück' },
      bottle: { one: 'Flasche', other: 'Flaschen' },
      package: { one: 'Paket', other: 'Pakete' },
    },
  },
  contact: {
    eyebrow: 'FoodShop', title: 'Kontakt',
    introduction: 'Haben Sie eine Frage zu unseren Produkten oder Dienstleistungen? Senden Sie uns Ihre Nachricht über das folgende Formular.',
    fields: {
      company: 'Unternehmen', lastName: 'Nachname', firstName: 'Vorname', address: 'Adresse',
      postalLocality: 'PLZ / Ort', postalPlaceholder: '1800 Vevey', phone: 'Telefon',
      email: 'E-Mail', message: 'Ihre Nachricht',
    },
    validation: {
      companyMax: 'Das Unternehmen darf höchstens 255 Zeichen umfassen.', lastNameRequired: 'Nachname ist erforderlich.',
      lastNameMax: 'Der Nachname darf höchstens 100 Zeichen umfassen.', firstNameRequired: 'Vorname ist erforderlich.',
      firstNameMax: 'Der Vorname darf höchstens 100 Zeichen umfassen.', addressRequired: 'Adresse ist erforderlich.',
      addressMax: 'Die Adresse darf höchstens 255 Zeichen umfassen.', postalRequired: 'PLZ / Ort ist erforderlich.',
      postalMax: 'PLZ / Ort darf höchstens 150 Zeichen umfassen.', phoneMax: 'Die Telefonnummer darf höchstens 50 Zeichen umfassen.',
      emailRequired: 'E-Mail ist erforderlich.', emailInvalid: 'Die E-Mail-Adresse ist ungültig.', emailMax: 'Die E-Mail-Adresse darf höchstens 254 Zeichen umfassen.',
      messageRequired: 'Nachricht ist erforderlich.', messageMax: 'Die Nachricht darf höchstens 2000 Zeichen umfassen.',
      captchaRequired: 'Bestätigungscode ist erforderlich.', captchaInvalid: 'Geben Sie die 6 angezeigten Zeichen ein.',
      privacyRequired: 'Sie müssen den Datenschutzbestimmungen zustimmen.',
    },
    captcha: {
      label: 'Bestätigungscode', help: 'Geben Sie die 6 angezeigten Zeichen ein. Gross- und Kleinschreibung wird nicht berücksichtigt.',
      refresh: 'Neuer Code', imageAlt: 'Visueller Bestätigungscode', loading: 'Bestätigungscode wird geladen…',
      loadError: 'Der Bestätigungscode konnte nicht geladen werden. Versuchen Sie es mit «Neuer Code» erneut.',
      incorrect: 'Der Bestätigungscode ist falsch. Ein neuer Code wurde erstellt.',
      expired: 'Der Bestätigungscode ist nicht mehr gültig. Ein neuer Code wurde erstellt.',
      unavailable: 'Der Bestätigungscode ist vorübergehend nicht verfügbar. Fordern Sie einen neuen Code an.',
    },
    privacy: 'Ich stimme den Datenschutzbestimmungen zu.', requiredNote: '* Pflichtfelder',
    submit: { pending: 'Nachricht wird gesendet…', pendingButton: 'WIRD GESENDET…', send: 'SENDEN' },
    feedback: {
      success: 'Ihre Nachricht wurde erfolgreich gesendet.',
      rateLimit: 'Es wurden zu viele Nachrichten gesendet. Bitte versuchen Sie es später erneut.',
      unavailable: 'Die Nachricht konnte derzeit nicht gesendet werden. Bitte versuchen Sie es später erneut.',
      generic: 'Beim Senden der Nachricht ist ein Fehler aufgetreten.',
    },
  },
};
