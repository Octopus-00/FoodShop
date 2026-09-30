export const translation = {
  common: {
    language: {
      fr: 'French', de: 'German', it: 'Italian', en: 'English',
      selectorLabel: 'Language', changingLabel: 'Changing language…',
      changeFailed: 'The language could not be changed.',
    },
    test: 'Multilingual foundation active.',
  },
  shared: { mascot: { waveAria: 'Make the FoodShop mascot wave' } },
  notFound: {
    title: 'Page not found',
    message: 'The page you are looking for does not exist or is no longer available.',
    back: 'Back to home',
  },
  public: {
    wordmarkAria: 'FoodShop, home',
    nav: { ariaLabel: 'Main navigation', home: 'Home', contact: 'Contact', login: 'Sign in' },
    footer: {
      contact: 'Contact', country: 'Switzerland', about: 'About us', information: 'Information',
      terms: 'Terms and conditions', privacy: 'Privacy', legal: 'Legal notice',
    },
  },
  home: {
    delivery: {
      title: 'Ordering and delivery', ordered: 'Ordered', today: 'today', delivered: 'Delivered',
      tomorrow: 'tomorrow', remaining: 'Time remaining', deliveredTomorrow: 'to receive delivery tomorrow',
    },
    hero: {
      eyebrow: 'Welcome to FoodShop', title: 'Your grocery store', emphasis: 'online.',
      description: 'Browse the catalogue, prepare your basket and order from your FoodShop account.',
      login: 'SIGN IN', contact: 'CONTACT US', note: 'Your shopping starts here.',
      artOne: 'Simply good.', artTwo: 'At your own pace.',
    },
    why: {
      eyebrow: 'The essentials, made simple', title: 'Why FoodShop?',
      onlineTitle: 'Online ordering', onlineBody: 'Choose your products and place your order from your account.',
      catalogTitle: 'Organised catalogue', catalogBody: 'Find products in categories that are easy to browse.',
      trackingTitle: 'Order tracking', trackingBody: 'View your orders from your FoodShop account.',
    },
    how: {
      eyebrow: 'Just a few steps to get started', title: 'How does it work?',
      introduction: 'A clear journey from selection to order.',
      loginTitle: 'Sign in', loginBody: 'Access your FoodShop account.',
      catalogTitle: 'Browse the catalogue', catalogBody: 'Explore our product categories.',
      cartTitle: 'Prepare your basket', cartBody: 'Choose what you need.',
      orderTitle: 'Place your order', orderBody: 'You can then find it in your account.',
    },
    universes: {
      eyebrow: 'Everything for your basket', title: 'Our ranges',
      introduction: 'Product categories for your everyday shopping.', shop: 'GO TO THE SHOP',
      grocery: 'Groceries', produce: 'Fruit + vegetables', drinks: 'Drinks', dairy: 'Dairy products',
      butcher: 'Meat', cleaning: 'Household care',
    },
    service: {
      eyebrow: 'Your own space', title: 'FoodShop for your everyday shopping.',
      description: 'For individuals and businesses. Browse the catalogue, place orders and track everything in one place.',
      contact: 'Have a question? Contact us',
    },
    final: {
      eyebrow: 'Your turn', title: 'Ready to discover FoodShop?',
      description: 'Your FoodShop account is ready for you.', login: 'SIGN IN', contact: 'CONTACT US',
    },
  },
  auth: {
    common: { login: 'Sign in', backToLogin: 'Back to sign in' },
    login: {
      title: 'Sign in to your account', emailLabel: 'Email address', passwordLabel: 'Password',
      forgot: 'Forgot your password?', submitting: 'SIGNING IN…', submit: 'SIGN IN',
    },
    forgotPassword: {
      title: 'Forgot your password?', emailLabel: 'Email address', submitting: 'SENDING…',
      submit: 'SEND LINK', success: 'If an account matches this address, a link has been sent.',
      error: 'The link could not be sent. Please try again.',
    },
    password: {
      setTitle: 'Set your password', resetTitle: 'Reset your password',
      instructions: 'Use the link you received by email.', newPasswordLabel: 'New password',
      confirmationLabel: 'Confirmation', submitting: 'SAVING…', submit: 'SAVE PASSWORD',
      setSuccess: 'Your password has been set.', resetSuccess: 'Your password has been reset.',
    },
    validation: {
      emailRequired: 'Email address is required.', emailInvalid: 'Enter a valid email address.',
      passwordRequired: 'Password is required.', passwordTooShort: 'Password must contain at least 8 characters.',
      passwordTooLong: 'Password must not exceed 1024 UTF-8 bytes.',
      passwordMismatch: 'Passwords do not match.',
    },
    feedback: {
      sessionExpired: 'Your session has expired. Please sign in again.',
      invalidCredentials: 'Incorrect email address or password.',
      invalidRequest: 'Unable to sign in. Check the information you entered.',
      unavailable: 'The service is temporarily unavailable. Please try again later.',
      navigationUnavailable: 'You signed in successfully, but navigation is unavailable.',
      invalidOrExpiredToken: 'This link is invalid or has expired.',
      invalidPassword: 'Password must contain at least 8 characters.',
    },
  },
  format: {
    unit: {
      piece: { one: 'piece', other: 'pieces' },
      bottle: { one: 'bottle', other: 'bottles' },
      package: { one: 'package', other: 'packages' },
    },
  },
  shop: {
    common: {
      retry: 'Try again',
      quantity: {
        ariaLabel: 'Quantity for {{product}}', invalid: 'Invalid quantity.',
        integerRequired: 'A whole number is required.', minimumOne: 'Minimum quantity: 1.',
        unavailable: 'Product unavailable',
      },
    },
    shell: {
      navigationAria: 'Main Shop navigation',
      catalog: 'Catalog', orders: 'Orders', cart: 'Cart', account: 'Account',
      headerAria: 'FoodShop, {{catalog}}',
      cartAria: {
        empty: 'Open cart, no items',
        one: 'Open cart, {{count}} item',
        other: 'Open cart, {{count}} items',
        unavailable: '{{cart}}, unavailable until a company is selected',
      },
      accountMenu: {
        open: 'Open account menu: {{account}}',
        individual: 'My account', company: 'Company account', employee: 'Employee account',
        default: 'Account', employeeRole: 'Employee', companyLoading: 'Loading company…',
        companyUnavailable: 'Company unavailable', selectCompany: 'Select a company',
        profile: 'My profile', orders: 'My orders', logoutPending: 'Signing out…',
        logout: 'Sign out',
        navigationError: 'You have been signed out. The sign-in page could not be displayed.',
        logoutError: 'Unable to sign out. Try again.',
      },
      companyContext: {
        eyebrow: 'Shop context', title: 'Current company', loading: 'Loading companies…',
        loadError: 'Unable to load your companies.', empty: 'No company is available for your account.',
        choose: 'Choose the company for the next cart', placeholder: 'Select a company',
        selected: 'Selected company: {{company}}',
        help: 'Select a company before preparing a cart.',
      },
    },
    catalogGate: {
      loading: 'Checking Shop opening hours…',
      closed: {
        title: 'The Company Shop is currently closed.',
        message: 'You can browse the catalog during opening hours.',
        viewCart: 'View my cart', refresh: 'Refresh',
      },
      contextRequired: {
        title: 'Choose a company',
        message: 'Select a company to browse its Shop.',
      },
      error: {
        title: 'Shop unavailable', message: 'Unable to check Shop opening hours.',
      },
    },
    catalog: {
      title: 'Catalog',
      search: {
        label: 'Search products', placeholder: 'Search by product or reference…',
        clear: 'Clear search',
      },
      count: { displayed: 'Showing', of: 'of', one: 'product', other: 'products' },
      categories: {
        title: 'Categories', open: 'Open categories', close: 'Close categories',
        filtersAria: 'Catalog filters', navigationAria: 'Browse by category',
        all: 'All products', loading: 'Loading…', loadError: 'Unable to load categories.',
      },
      products: {
        title: 'Products', clearFilters: 'Clear filters', loading: 'Loading catalog…',
        loadError: 'Unable to load the catalog. Try again.', empty: 'No products found.',
        nextLoadError: 'Unable to load more products.', loadingMore: 'Loading more products…',
        allLoaded: 'All products are loaded.',
      },
      table: {
        quantity: 'Qty', article: 'Product', detail: 'Details', price: 'Price', unit: 'Unit',
        weight: 'Weight', origin: 'Origin',
      },
      product: {
        enlargeImage: 'Enlarge image of {{product}}', unavailable: 'Unavailable',
        normalNetPrice: 'Regular net price:', netPrice: 'Net price:',
        promotionalPrice: 'Promotional price', promotionShort: 'Promo',
        netVat: 'Net · VAT {{rate}}', onePackageWeight: '1 package: {{weight}}',
        packageOne: 'package', packageOther: 'packages',
      },
      promotion: {
        threshold: 'From {{quantity}}', packageAbbreviation: 'pkg.',
        accessible: 'From {{threshold}}, previous price {{oldPrice}} per {{unit}}, new price {{newPrice}} per {{unit}}.',
      },
      image: {
        close: 'Close image', loadError: 'Unable to load the image.',
        alt: 'Image of {{product}}',
      },
    },
    cart: {
      title: 'Cart', contentAria: 'Cart contents',
      count: { one: 'item', other: 'items' },
      package: { one: 'package', other: 'packages' },
      empty: { message: 'Your cart is empty.', back: 'Back to catalog' },
      validation: {
        loading: 'Checking prices and availability…',
        unavailable: 'The product is unavailable in your catalog or there is insufficient stock.',
      },
      table: {
        article: 'Product', quantity: 'Quantity', unitNetPrice: 'Unit price excl. VAT',
        subtotalNet: 'Subtotal excl. VAT', action: 'Action',
      },
      line: {
        packageWeight: '{{weight}}/package', totalWeight: 'Total weight {{weight}}', promotion: 'Promo',
        netSuffix: 'excl. VAT', remove: 'Remove', removeAria: 'Remove {{product}} from cart',
        unitNetPriceAria: 'Unit price excl. VAT {{price}}', subtotalNetAria: 'Subtotal excl. VAT {{price}}',
      },
      summary: {
        totalNet: 'Total excl. VAT', note: 'The final amount will be recalculated when the order is confirmed.',
        rounding: 'Rounded to CHF 0.05', clear: 'Clear cart', pending: 'Placing order…',
        checkout: 'Place order',
      },
      errors: {
        validation: 'Unable to check the cart prices. Try again.',
        invalidRequest: 'The cart contains invalid data. Check the quantities.',
        unauthorized: 'Your session has expired. Sign in again to place an order.',
        csrf: 'The security check failed. Reload the page and try again.',
        forbidden: 'You are not allowed to place this order.',
        productUnavailable: 'A product in the cart is no longer available.',
        companyClosed: 'The Company Shop is currently closed. Try again during opening hours.',
        conflict: 'The cart is no longer compatible with the catalog or stock. Check it and try again.',
        unprocessable: 'The order cannot be processed. Check your profile and the minimum amount.',
        generic: 'Unable to place the order. Try again.',
      },
    },
    checkout: {
      success: {
        confirmedTitle: 'Order placed',
        confirmedMessage: 'Your order has been submitted.',
        orderNumber: 'Order number',
        definitiveTotal: 'Final total incl. VAT',
        unavailableTitle: 'Confirmation unavailable',
        unavailableMessage: 'This page does not match an order confirmed during this navigation.',
        viewOrder: 'View my order',
      },
    },
    orders: {
      list: {
        title: 'My orders', loading: 'Loading your orders…', loadError: 'Unable to load your orders.',
        empty: 'You have not placed any orders yet.', backToCatalog: 'Back to catalog',
        ariaLabel: 'List of your orders', order: 'Order', date: 'Date', status: 'Status', payment: 'Payment',
        totalGross: 'Total incl. VAT', view: 'View', viewAria: 'View order {{order}}', paginationAria: 'Order pagination',
        previous: 'Previous', page: 'Page {{page}}', next: 'Next',
      },
      detail: {
        fallbackTitle: 'Order', navigationAria: 'Order navigation', back: 'Back to my orders',
        loading: 'Loading order…', notFound: 'Order not found', myOrders: 'My orders',
        loadError: 'Unable to load the order', title: 'Order {{order}}', invoice: 'View invoice',
        refresh: 'Refresh', summaryAria: 'Order summary', date: 'Date', status: 'Status', payment: 'Payment',
        deliveryAddress: 'Delivery address', items: 'Items', article: 'Item', quantity: 'Quantity',
        weight: 'Weight', totalWeight: 'Total weight', netPrice: 'Price excl. VAT', netTotal: 'Total excl. VAT', origin: 'Origin',
        weightNotApplicable: 'Weight not applicable', totalWeightNotApplicable: 'Total weight not applicable',
        vat: 'VAT', totals: 'Totals', totalNet: 'Total excl. VAT', rounding: 'Rounding', totalGross: 'Total incl. VAT', tracking: 'Tracking',
      },
      status: {
        pending: 'Order received', validated: 'Order validated', preparation: 'In preparation', delivery: 'Out for delivery',
        delivered: 'Delivered', cancelled: 'Cancelled', unknown: 'Status unavailable',
      },
      payment: {
        cancelled: 'No payment — order cancelled', combined: '{{mode}} · {{status}}',
        mode: { invoice: 'Invoice', delivery: 'On delivery', unknown: 'Payment method unavailable' },
        status: { pending: 'pending', paid: 'paid', overdue: 'overdue', unknown: 'status unavailable' },
      },
      event: {
        created: 'Order received', validated: 'Order validated', preparationStarted: 'Preparation started',
        deliveryStarted: 'Delivery started', delivered: 'Order delivered', cancelled: 'Order cancelled',
        unknown: 'Event unavailable',
      },
    },
    invoice: {
      navigation: { ariaLabel: 'Invoice navigation', backToOrder: 'Back to order' },
      state: { loading: 'Loading invoice…', myOrders: 'My orders' },
      error: {
        notFoundTitle: 'Invoice not found', unavailable: 'This invoice is not available.',
        loadError: 'Unable to load the invoice',
      },
      pdf: {
        download: 'Download PDF', downloadAria: 'Download invoice {{invoice}} as a PDF',
        unavailable: 'PDF unavailable.',
      },
      seller: { ariaLabel: 'Seller', logoAlt: 'Seller logo', uid: 'UID', vatNumber: 'VAT no.' },
      billingTitle: 'BILLING ADDRESS', title: 'INVOICE', number: 'Invoice number',
      date: 'Date', orderNumber: 'Order number', lineNetAmount: 'Amount excl. VAT',
      vat: { summaryTitle: 'VAT summary', rate: 'VAT rate', taxableBase: 'Taxable amount', amount: 'VAT amount' },
      totals: {
        ariaLabel: 'Totals', totalVat: 'Total VAT', creditApplied: 'Credit note applied',
        amountDue: 'Amount due',
      },
    },
    profile: {
      title: 'My profile', notProvided: 'Not provided',
      state: { loading: 'Loading your profile…', loadError: 'Unable to load your profile.' },
      section: {
        personal: 'Personal information', address: 'Address', customer: 'Customer information',
      },
      field: {
        firstName: 'First name', lastName: 'Last name', email: 'Email', phone: 'Phone',
        address: 'Address', postalCode: 'Postcode', locality: 'Town', country: 'Country',
        customerNumber: 'Customer number',
      },
    },
  },
  contact: {
    eyebrow: 'FoodShop', title: 'Contact',
    introduction: 'Do you have a question about our products or services? Send us a message using the form below.',
    fields: {
      company: 'Company', lastName: 'Last name', firstName: 'First name', address: 'Address',
      postalLocality: 'Postcode / Town', postalPlaceholder: '1800 Vevey', phone: 'Phone',
      email: 'Email', message: 'Your message',
    },
    validation: {
      companyMax: 'Company must be no more than 255 characters.', lastNameRequired: 'Last name is required.',
      lastNameMax: 'Last name must be no more than 100 characters.', firstNameRequired: 'First name is required.',
      firstNameMax: 'First name must be no more than 100 characters.', addressRequired: 'Address is required.',
      addressMax: 'Address must be no more than 255 characters.', postalRequired: 'Postcode / Town is required.',
      postalMax: 'Postcode / Town must be no more than 150 characters.', phoneMax: 'Phone must be no more than 50 characters.',
      emailRequired: 'Email is required.', emailInvalid: 'Email address is invalid.', emailMax: 'Email must be no more than 254 characters.',
      messageRequired: 'Message is required.', messageMax: 'Message must be no more than 2000 characters.',
      captchaRequired: 'Confirmation code is required.', captchaInvalid: 'Enter the 6 characters shown.',
      privacyRequired: 'You must accept the data protection provisions.',
    },
    captcha: {
      label: 'Confirmation code', help: 'Copy the 6 characters shown. The code is not case-sensitive.',
      refresh: 'New code', imageAlt: 'Visual confirmation code', loading: 'Loading confirmation code…',
      loadError: 'The confirmation code could not be loaded. Use “New code” to try again.',
      incorrect: 'The confirmation code is incorrect. A new code has been generated.',
      expired: 'The confirmation code is no longer valid. A new code has been generated.',
      unavailable: 'The confirmation code is temporarily unavailable. Request a new code.',
    },
    privacy: 'I accept the data protection provisions.', requiredNote: '* Required fields',
    submit: { pending: 'Sending…', pendingButton: 'SENDING…', send: 'SEND' },
    feedback: {
      success: 'Your message has been sent successfully.',
      rateLimit: 'Too many messages have been sent. Please try again later.',
      unavailable: 'The message could not be sent at this time. Please try again later.',
      generic: 'An error occurred while sending the message.',
    },
  },
};
