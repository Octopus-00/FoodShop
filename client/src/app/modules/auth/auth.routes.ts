import { Routes } from '@angular/router';

import { PublicLayout } from '../../layouts/public-layout/public-layout';
import { LoginPage } from './pages/login/login';
import { ForgotPasswordPage } from './pages/forgot-password/forgot-password';
import { PasswordPage } from './pages/password/password';

/**
 * Routes standalone des parcours d'authentification publics.
 * Chaque tableau est chargé sous un préfixe racine distinct et réutilise `PublicLayout`.
 * Les formulaires et la session sont détaillés dans DOC-D.
 */
export const AUTH_ROUTES: Routes = [
  {
    path: '',
    component: PublicLayout,
    children: [
      {
        path: '',
        pathMatch: 'full',
        component: LoginPage,
      },
    ],
  },
];

// La demande de lien possède sa propre page, sans mode de mot de passe à choisir.
export const FORGOT_PASSWORD_ROUTES: Routes = [
  { path: '', component: PublicLayout, children: [{ path: '', component: ForgotPasswordPage }] },
];

// Set et reset partagent le même composant ; la donnée de route sélectionne le workflow
// sans dupliquer le formulaire.
export const SET_PASSWORD_ROUTES: Routes = [
  { path: '', component: PublicLayout, children: [{ path: '', component: PasswordPage, data: { mode: 'set' } }] },
];

export const RESET_PASSWORD_ROUTES: Routes = [
  { path: '', component: PublicLayout, children: [{ path: '', component: PasswordPage, data: { mode: 'reset' } }] },
];
