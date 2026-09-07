import { Routes } from '@angular/router';

import { PublicLayout } from '../../layouts/public-layout/public-layout';
import { LoginPage } from './pages/login/login';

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
