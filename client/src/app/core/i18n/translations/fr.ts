export const translation = {
  common: {
    language: {
      fr: 'Français', de: 'Allemand', it: 'Italien', en: 'Anglais',
      selectorLabel: 'Langue', changingLabel: 'Changement de langue…',
      changeFailed: 'Impossible de changer la langue.',
    },
    test: 'Socle multilingue actif.',
  },
  public: {
    wordmarkAria: 'FoodShop, accueil',
    nav: { ariaLabel: 'Navigation principale', home: 'Accueil', contact: 'Contact', login: 'Se connecter' },
    footer: {
      contact: 'Contact', country: 'Suisse', about: 'À propos', information: 'Informations',
      terms: 'Conditions générales', privacy: 'Confidentialité', legal: 'Mentions légales',
    },
  },
  home: {
    delivery: {
      title: 'Commande et livraison', ordered: 'Commandé', today: 'aujourd’hui', delivered: 'Livré',
      tomorrow: 'demain', remaining: 'Il vous reste', deliveredTomorrow: 'pour être livré demain',
    },
    hero: {
      eyebrow: 'Bienvenue chez FoodShop', title: 'Votre épicerie,', emphasis: 'en ligne.',
      description: 'Parcourez le catalogue, préparez votre panier et commandez depuis votre espace FoodShop.',
      login: 'SE CONNECTER', contact: 'NOUS CONTACTER', note: 'Vos courses commencent ici.',
      artOne: 'Simplement bon.', artTwo: 'À votre rythme.',
    },
    why: {
      eyebrow: 'Les essentiels, sans détour', title: 'Pourquoi FoodShop ?',
      onlineTitle: 'Commande en ligne', onlineBody: 'Choisissez vos produits et passez commande depuis votre espace.',
      catalogTitle: 'Catalogue organisé', catalogBody: 'Retrouvez les produits dans des familles faciles à parcourir.',
      trackingTitle: 'Suivi de vos commandes', trackingBody: 'Consultez vos commandes depuis votre compte FoodShop.',
    },
    how: {
      eyebrow: 'Tout commence en quelques étapes', title: 'Comment ça marche ?',
      introduction: 'Un parcours clair, de la sélection à la commande.',
      loginTitle: 'Connectez-vous', loginBody: 'Accédez à votre espace FoodShop.',
      catalogTitle: 'Parcourez le catalogue', catalogBody: 'Explorez les univers de produits.',
      cartTitle: 'Préparez votre panier', cartBody: 'Choisissez ce dont vous avez besoin.',
      orderTitle: 'Passez votre commande', orderBody: 'Retrouvez-la ensuite dans votre espace.',
    },
    universes: {
      eyebrow: 'De quoi remplir votre panier', title: 'Nos univers',
      introduction: 'Des familles de produits pour vos achats du quotidien.', shop: 'ACCÉDER AU SHOP',
      grocery: 'Épicerie', produce: 'Fruits + légumes', drinks: 'Boissons', dairy: 'Produits laitiers',
      butcher: 'Boucherie', cleaning: 'Entretien',
    },
    service: {
      eyebrow: 'Un espace pour vous', title: 'FoodShop pour vos achats du quotidien.',
      description: 'Pour particuliers et entreprises. Parcourez le catalogue, passez commande et retrouvez votre suivi dans un même espace.',
      contact: 'Une question ? Contactez-nous',
    },
    final: {
      eyebrow: 'À vous de jouer', title: 'Prêt à découvrir FoodShop ?',
      description: 'Votre espace vous attend.', login: 'SE CONNECTER', contact: 'NOUS CONTACTER',
    },
  },
  auth: {
    common: { login: 'Se connecter', backToLogin: 'Retour à la connexion' },
    login: {
      title: 'Connexion à votre espace', emailLabel: 'Adresse e-mail', passwordLabel: 'Mot de passe',
      forgot: 'Mot de passe oublié ?', submitting: 'CONNEXION…', submit: 'SE CONNECTER',
    },
    forgotPassword: {
      title: 'Mot de passe oublié', emailLabel: 'Adresse e-mail', submitting: 'ENVOI…',
      submit: 'ENVOYER LE LIEN', success: 'Si un compte correspond à cette adresse, un lien a été envoyé.',
      error: "Impossible d'envoyer le lien. Réessayez.",
    },
    password: {
      setTitle: 'Définir votre mot de passe', resetTitle: 'Réinitialiser votre mot de passe',
      instructions: 'Utilisez le lien reçu par e-mail.', newPasswordLabel: 'Nouveau mot de passe',
      confirmationLabel: 'Confirmation', submitting: 'ENREGISTREMENT…', submit: 'ENREGISTRER LE MOT DE PASSE',
      setSuccess: 'Votre mot de passe a été défini.', resetSuccess: 'Votre mot de passe a été réinitialisé.',
    },
    validation: {
      emailRequired: "L'adresse e-mail est requise.", emailInvalid: 'Saisissez une adresse e-mail valide.',
      passwordRequired: 'Le mot de passe est requis.', passwordTooShort: 'Le mot de passe doit contenir au moins 8 caractères.',
      passwordTooLong: 'Le mot de passe ne doit pas dépasser 1024 octets UTF-8.',
      passwordMismatch: 'Les mots de passe ne correspondent pas.',
    },
    feedback: {
      sessionExpired: 'Votre session a expiré. Veuillez vous reconnecter.',
      invalidCredentials: 'Adresse e-mail ou mot de passe incorrect.',
      invalidRequest: 'Impossible de vous connecter. Vérifiez les informations saisies.',
      unavailable: 'Le service est momentanément indisponible. Réessayez plus tard.',
      navigationUnavailable: 'Connexion réussie, mais la navigation est indisponible.',
      invalidOrExpiredToken: 'Ce lien est invalide ou a expiré.',
      invalidPassword: 'Le mot de passe doit contenir au moins 8 caractères.',
    },
  },
  format: {
    unit: {
      piece: { one: 'pièce', other: 'pièces' },
      bottle: { one: 'bouteille', other: 'bouteilles' },
      package: { one: 'colis', other: 'colis' },
    },
  },
  shop: {
    common: {
      retry: 'Réessayer',
      quantity: {
        ariaLabel: 'Quantité pour {{product}}', invalid: 'Quantité invalide.',
        integerRequired: 'Quantité entière requise.', minimumOne: 'Quantité minimale : 1.',
        unavailable: 'Produit indisponible',
      },
    },
    catalog: {
      title: 'Catalogue',
      search: {
        label: 'Rechercher des produits', placeholder: 'Rechercher un produit, une référence…',
        clear: 'Effacer la recherche',
      },
      count: { displayed: 'Affiché', of: 'sur', one: 'produit', other: 'produits' },
      categories: {
        title: 'Catégories', open: 'Ouvrir les catégories', close: 'Fermer les catégories',
        filtersAria: 'Filtres du catalogue', navigationAria: 'Navigation par catégorie',
        all: 'Tous les produits', loading: 'Chargement…',
        loadError: 'Impossible de charger les catégories.',
      },
      products: {
        title: 'Produits', clearFilters: 'Effacer les filtres', loading: 'Chargement du catalogue…',
        loadError: 'Impossible de charger le catalogue. Réessayez.', empty: 'Aucun produit trouvé.',
        nextLoadError: 'Impossible de charger la suite.', loadingMore: 'Chargement de la suite…',
        allLoaded: 'Tous les produits sont chargés.',
      },
      table: {
        quantity: 'Qté', article: 'Article', detail: 'Détail', price: 'Prix', unit: 'Unité',
        weight: 'Poids', origin: 'Origine',
      },
      product: {
        enlargeImage: 'Agrandir l’image de {{product}}', unavailable: 'Indisponible',
        normalNetPrice: 'Prix normal HT :', netPrice: 'Prix HT :',
        promotionalPrice: 'Prix promotionnel', promotionShort: 'Promo',
        netVat: 'HT · TVA {{rate}}', onePackageWeight: '1 conditionnement : {{weight}}',
        packageOne: 'conditionnement', packageOther: 'conditionnements',
      },
      promotion: {
        threshold: 'Dès {{quantity}}', packageAbbreviation: 'cond.',
        accessible: 'Dès {{threshold}}, ancien prix {{oldPrice}} par {{unit}}, nouveau prix {{newPrice}} par {{unit}}.',
      },
      image: {
        close: 'Fermer l’image', loadError: 'Impossible de charger l’image.',
        alt: 'Image de {{product}}',
      },
    },
  },
  contact: {
    eyebrow: 'FoodShop', title: 'Contact',
    introduction: 'Une question sur nos produits ou nos services ? Envoyez-nous votre message à l’aide du formulaire ci-dessous.',
    fields: {
      company: 'Entreprise', lastName: 'Nom', firstName: 'Prénom', address: 'Adresse',
      postalLocality: 'NPA / Localité', postalPlaceholder: '1800 Vevey', phone: 'Téléphone',
      email: 'E-mail', message: 'Votre message',
    },
    validation: {
      companyMax: 'Entreprise limitée à 255 caractères.', lastNameRequired: 'Nom requis.',
      lastNameMax: 'Nom limité à 100 caractères.', firstNameRequired: 'Prénom requis.',
      firstNameMax: 'Prénom limité à 100 caractères.', addressRequired: 'Adresse requise.',
      addressMax: 'Adresse limitée à 255 caractères.', postalRequired: 'NPA / Localité requis.',
      postalMax: 'NPA / Localité limité à 150 caractères.', phoneMax: 'Téléphone limité à 50 caractères.',
      emailRequired: 'E-mail requis.', emailInvalid: 'E-mail invalide.', emailMax: 'E-mail limité à 254 caractères.',
      messageRequired: 'Message requis.', messageMax: 'Message limité à 2000 caractères.',
      captchaRequired: 'Code de confirmation requis.', captchaInvalid: 'Saisissez les 6 caractères affichés.',
      privacyRequired: 'Vous devez accepter les dispositions de protection des données.',
    },
    captcha: {
      label: 'Code de confirmation', help: "Recopiez les 6 caractères affichés. La casse n'est pas prise en compte.",
      refresh: 'Nouveau code', imageAlt: 'Code de confirmation visuel', loading: 'Chargement du code de confirmation…',
      loadError: 'Le code de confirmation n’a pas pu être chargé. Utilisez « Nouveau code » pour réessayer.',
      incorrect: 'Le code de confirmation est incorrect. Un nouveau code a été généré.',
      expired: "Le code de confirmation n'est plus valide. Un nouveau code a été généré.",
      unavailable: 'Le code de confirmation est temporairement indisponible. Demandez un nouveau code.',
    },
    privacy: 'J’accepte les dispositions de protection des données.', requiredNote: '* Champs obligatoires',
    submit: { pending: 'Envoi en cours…', pendingButton: 'ENVOI EN COURS…', send: 'ENVOYER' },
    feedback: {
      success: 'Votre message a bien été envoyé.',
      rateLimit: 'Trop de messages ont été envoyés. Veuillez réessayer plus tard.',
      unavailable: 'Le message n’a pas pu être envoyé pour le moment. Veuillez réessayer plus tard.',
      generic: 'Une erreur est survenue lors de l’envoi du message.',
    },
  },
};
