import { Routes } from '@angular/router';

import { PublicLayout } from '../../layouts/public-layout/public-layout';
import { LoginPage } from './pages/login/login';
import { ForgotPasswordPage } from './pages/forgot-password/forgot-password';
import { PasswordPage } from './pages/password/password';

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

export const FORGOT_PASSWORD_ROUTES: Routes = [
  { path: '', component: PublicLayout, children: [{ path: '', component: ForgotPasswordPage }] },
];

export const SET_PASSWORD_ROUTES: Routes = [
  { path: '', component: PublicLayout, children: [{ path: '', component: PasswordPage, data: { mode: 'set' } }] },
];

export const RESET_PASSWORD_ROUTES: Routes = [
  { path: '', component: PublicLayout, children: [{ path: '', component: PasswordPage, data: { mode: 'reset' } }] },
];
