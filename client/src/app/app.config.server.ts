import { ApplicationConfig, mergeApplicationConfig } from '@angular/core';
import { provideServerRendering, withRoutes } from '@angular/ssr';

import { appConfig } from './app.config';
import { serverRoutes } from './app.routes.server';
import {
  LOCALE_LOCAL_STORAGE,
  LOCALE_NAVIGATOR,
  LocaleNavigator,
} from './core/i18n/locale.service';

const serverNavigator: LocaleNavigator = { languages: [], language: '' };

const serverConfig: ApplicationConfig = {
  providers: [
    provideServerRendering(withRoutes(serverRoutes)),
    { provide: LOCALE_LOCAL_STORAGE, useValue: null },
    { provide: LOCALE_NAVIGATOR, useValue: serverNavigator },
  ],
};

export const config = mergeApplicationConfig(appConfig, serverConfig);
