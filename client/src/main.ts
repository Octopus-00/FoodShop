import { mergeApplicationConfig } from '@angular/core';
import { bootstrapApplication } from '@angular/platform-browser';
import { appConfig } from './app/app.config';
import { browserConfig } from './app/app.config.browser';
import { App } from './app/app';

/**
 * Point d'entrée navigateur de FoodShop.
 * L'application est standalone : Angular démarre directement le composant racine `App`
 * avec les providers globaux regroupés dans `appConfig`, sans passer par un AppModule.
 * Voir docs/angular/DOC-B-demarrage-et-structure.md.
 */
bootstrapApplication(App, mergeApplicationConfig(appConfig, browserConfig))
  .catch((err) => console.error(err));
