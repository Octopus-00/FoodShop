package products

import _ "embed"

// defaultProductImage est un unique placeholder PNG partagé. Il n'est jamais
// copié par produit, stocké dans image_path ni envoyé vers l'Outbox.
//
//go:embed assets/product-default.png
var defaultProductImage []byte
