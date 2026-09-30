export const translation = {
  common: {
    language: {
      fr: 'Francese', de: 'Tedesco', it: 'Italiano', en: 'Inglese',
      selectorLabel: 'Lingua', changingLabel: 'Cambio della lingua…',
      changeFailed: 'Impossibile cambiare la lingua.',
    },
    test: 'Base multilingue attiva.',
  },
  public: {
    wordmarkAria: 'FoodShop, pagina iniziale',
    nav: { ariaLabel: 'Navigazione principale', home: 'Home', contact: 'Contatti', login: 'Accedi' },
    footer: {
      contact: 'Contatti', country: 'Svizzera', about: 'Chi siamo', information: 'Informazioni',
      terms: 'Condizioni generali', privacy: 'Privacy', legal: 'Note legali',
    },
  },
  home: {
    delivery: {
      title: 'Ordine e consegna', ordered: 'Ordinato', today: 'oggi', delivered: 'Consegnato',
      tomorrow: 'domani', remaining: 'Tempo restante', deliveredTomorrow: 'per ricevere la consegna domani',
    },
    hero: {
      eyebrow: 'Benvenuti su FoodShop', title: 'Il vostro negozio di alimentari', emphasis: 'online.',
      description: 'Sfogliate il catalogo, preparate il carrello e ordinate dal vostro spazio FoodShop.',
      login: 'ACCEDI', contact: 'CONTATTACI', note: 'La vostra spesa comincia qui.',
      artOne: 'Semplicemente buono.', artTwo: 'Al vostro ritmo.',
    },
    why: {
      eyebrow: 'Tutto l’essenziale, senza complicazioni', title: 'Perché FoodShop?',
      onlineTitle: 'Ordini online', onlineBody: 'Scegliete i prodotti e ordinate dal vostro spazio personale.',
      catalogTitle: 'Catalogo organizzato', catalogBody: 'Trovate i prodotti in categorie facili da consultare.',
      trackingTitle: 'Tracciamento degli ordini', trackingBody: 'Consultate i vostri ordini dal vostro account FoodShop.',
    },
    how: {
      eyebrow: 'Bastano pochi passaggi', title: 'Come funziona?',
      introduction: 'Un percorso chiaro, dalla scelta all’ordine.',
      loginTitle: 'Accedete', loginBody: 'Entrate nel vostro spazio FoodShop.',
      catalogTitle: 'Sfogliate il catalogo', catalogBody: 'Esplorate le categorie di prodotti.',
      cartTitle: 'Preparate il carrello', cartBody: 'Scegliete ciò di cui avete bisogno.',
      orderTitle: 'Effettuate l’ordine', orderBody: 'Lo ritroverete poi nel vostro spazio.',
    },
    universes: {
      eyebrow: 'Tutto per riempire il carrello', title: 'Le nostre categorie',
      introduction: 'Categorie di prodotti per la spesa quotidiana.', shop: 'VAI AL NEGOZIO',
      grocery: 'Alimentari', produce: 'Frutta + verdura', drinks: 'Bevande', dairy: 'Latticini',
      butcher: 'Macelleria', cleaning: 'Pulizia',
    },
    service: {
      eyebrow: 'Uno spazio per voi', title: 'FoodShop per la vostra spesa quotidiana.',
      description: 'Per privati e aziende. Sfogliate il catalogo, ordinate e seguite tutto da un unico spazio.',
      contact: 'Avete una domanda? Contattateci',
    },
    final: {
      eyebrow: 'Ora tocca a voi', title: 'Pronti a scoprire FoodShop?',
      description: 'Il vostro spazio vi aspetta.', login: 'ACCEDI', contact: 'CONTATTACI',
    },
  },
  auth: {
    common: { login: 'Accedi', backToLogin: "Torna all'accesso" },
    login: {
      title: 'Accedi al vostro account', emailLabel: 'Indirizzo e-mail', passwordLabel: 'Password',
      forgot: 'Password dimenticata?', submitting: 'ACCESSO…', submit: 'ACCEDI',
    },
    forgotPassword: {
      title: 'Password dimenticata', emailLabel: 'Indirizzo e-mail', submitting: 'INVIO…',
      submit: 'INVIA IL LINK', success: 'È stato inviato un link se esiste un account associato a questo indirizzo.',
      error: 'Non è stato possibile inviare il link. Riprovate.',
    },
    password: {
      setTitle: 'Imposta la password', resetTitle: 'Reimposta la password',
      instructions: 'Utilizzate il link ricevuto via e-mail.', newPasswordLabel: 'Nuova password',
      confirmationLabel: 'Conferma', submitting: 'SALVATAGGIO…', submit: 'SALVA LA PASSWORD',
      setSuccess: 'La password è stata impostata.', resetSuccess: 'La password è stata reimpostata.',
    },
    validation: {
      emailRequired: "L'indirizzo e-mail è obbligatorio.", emailInvalid: 'Inserite un indirizzo e-mail valido.',
      passwordRequired: 'La password è obbligatoria.', passwordTooShort: 'La password deve contenere almeno 8 caratteri.',
      passwordTooLong: 'La password non può superare 1024 byte UTF-8.',
      passwordMismatch: 'Le password non corrispondono.',
    },
    feedback: {
      sessionExpired: 'La sessione è scaduta. Accedete nuovamente.',
      invalidCredentials: 'Indirizzo e-mail o password non corretti.',
      invalidRequest: "Impossibile accedere. Verificate i dati inseriti.",
      unavailable: 'Il servizio è temporaneamente non disponibile. Riprovate più tardi.',
      navigationUnavailable: "L'accesso è riuscito, ma la navigazione non è disponibile.",
      invalidOrExpiredToken: 'Questo link non è valido o è scaduto.',
      invalidPassword: 'La password deve contenere almeno 8 caratteri.',
    },
  },
  format: {
    unit: {
      piece: { one: 'pezzo', other: 'pezzi' },
      bottle: { one: 'bottiglia', other: 'bottiglie' },
      package: { one: 'collo', other: 'colli' },
    },
  },
  shop: {
    common: {
      retry: 'Riprova',
      quantity: {
        ariaLabel: 'Quantità per {{product}}', invalid: 'Quantità non valida.',
        integerRequired: 'È richiesta una quantità intera.', minimumOne: 'Quantità minima: 1.',
        unavailable: 'Prodotto non disponibile',
      },
    },
    catalog: {
      title: 'Catalogo',
      search: {
        label: 'Cerca prodotti', placeholder: 'Cerca un prodotto o un riferimento…',
        clear: 'Cancella la ricerca',
      },
      count: { displayed: 'Visualizzati', of: 'di', one: 'prodotto', other: 'prodotti' },
      categories: {
        title: 'Categorie', open: 'Apri le categorie', close: 'Chiudi le categorie',
        filtersAria: 'Filtri del catalogo', navigationAria: 'Navigazione per categoria',
        all: 'Tutti i prodotti', loading: 'Caricamento…',
        loadError: 'Impossibile caricare le categorie.',
      },
      products: {
        title: 'Prodotti', clearFilters: 'Cancella i filtri', loading: 'Caricamento del catalogo…',
        loadError: 'Impossibile caricare il catalogo. Riprovate.', empty: 'Nessun prodotto trovato.',
        nextLoadError: 'Impossibile caricare altri prodotti.',
        loadingMore: 'Caricamento di altri prodotti…', allLoaded: 'Tutti i prodotti sono stati caricati.',
      },
      table: {
        quantity: 'Q.tà', article: 'Articolo', detail: 'Dettaglio', price: 'Prezzo', unit: 'Unità',
        weight: 'Peso', origin: 'Origine',
      },
      product: {
        enlargeImage: 'Ingrandisci l’immagine di {{product}}', unavailable: 'Non disponibile',
        normalNetPrice: 'Prezzo normale IVA esclusa:', netPrice: 'Prezzo IVA esclusa:',
        promotionalPrice: 'Prezzo promozionale', promotionShort: 'Promo',
        netVat: 'IVA escl. · IVA {{rate}}', onePackageWeight: '1 confezione: {{weight}}',
        packageOne: 'confezione', packageOther: 'confezioni',
      },
      promotion: {
        threshold: 'A partire da {{quantity}}', packageAbbreviation: 'conf.',
        accessible: 'A partire da {{threshold}}, prezzo precedente {{oldPrice}} per {{unit}}, nuovo prezzo {{newPrice}} per {{unit}}.',
      },
      image: {
        close: 'Chiudi l’immagine', loadError: 'Impossibile caricare l’immagine.',
        alt: 'Immagine di {{product}}',
      },
    },
  },
  contact: {
    eyebrow: 'FoodShop', title: 'Contatti',
    introduction: 'Avete una domanda sui nostri prodotti o servizi? Inviateci un messaggio tramite il modulo seguente.',
    fields: {
      company: 'Azienda', lastName: 'Cognome', firstName: 'Nome', address: 'Indirizzo',
      postalLocality: 'NPA / Località', postalPlaceholder: '1800 Vevey', phone: 'Telefono',
      email: 'E-mail', message: 'Il vostro messaggio',
    },
    validation: {
      companyMax: 'L’azienda può contenere al massimo 255 caratteri.', lastNameRequired: 'Il cognome è obbligatorio.',
      lastNameMax: 'Il cognome può contenere al massimo 100 caratteri.', firstNameRequired: 'Il nome è obbligatorio.',
      firstNameMax: 'Il nome può contenere al massimo 100 caratteri.', addressRequired: 'L’indirizzo è obbligatorio.',
      addressMax: 'L’indirizzo può contenere al massimo 255 caratteri.', postalRequired: 'NPA / Località è obbligatorio.',
      postalMax: 'NPA / Località può contenere al massimo 150 caratteri.', phoneMax: 'Il telefono può contenere al massimo 50 caratteri.',
      emailRequired: 'L’e-mail è obbligatoria.', emailInvalid: 'L’indirizzo e-mail non è valido.', emailMax: 'L’e-mail può contenere al massimo 254 caratteri.',
      messageRequired: 'Il messaggio è obbligatorio.', messageMax: 'Il messaggio può contenere al massimo 2000 caratteri.',
      captchaRequired: 'Il codice di conferma è obbligatorio.', captchaInvalid: 'Inserite i 6 caratteri visualizzati.',
      privacyRequired: 'È necessario accettare le disposizioni sulla protezione dei dati.',
    },
    captcha: {
      label: 'Codice di conferma', help: 'Copiate i 6 caratteri visualizzati. Non fa distinzione tra maiuscole e minuscole.',
      refresh: 'Nuovo codice', imageAlt: 'Codice di conferma visivo', loading: 'Caricamento del codice di conferma…',
      loadError: 'Impossibile caricare il codice di conferma. Utilizzate «Nuovo codice» per riprovare.',
      incorrect: 'Il codice di conferma non è corretto. È stato generato un nuovo codice.',
      expired: 'Il codice di conferma non è più valido. È stato generato un nuovo codice.',
      unavailable: 'Il codice di conferma è temporaneamente non disponibile. Richiedete un nuovo codice.',
    },
    privacy: 'Accetto le disposizioni sulla protezione dei dati.', requiredNote: '* Campi obbligatori',
    submit: { pending: 'Invio in corso…', pendingButton: 'INVIO IN CORSO…', send: 'INVIA' },
    feedback: {
      success: 'Il vostro messaggio è stato inviato correttamente.',
      rateLimit: 'Sono stati inviati troppi messaggi. Riprovate più tardi.',
      unavailable: 'Al momento non è stato possibile inviare il messaggio. Riprovate più tardi.',
      generic: 'Si è verificato un errore durante l’invio del messaggio.',
    },
  },
};
