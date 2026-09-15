import { Routes } from '@angular/router';

import { PublicLayout } from '../../layouts/public-layout/public-layout';
import { HomePage } from './pages/home/home';
import { ContactPage } from './pages/contact/contact';

export const PUBLIC_ROUTES: Routes = [
  {
    path: '',
    component: PublicLayout,
    children: [
      {
        path: '',
        pathMatch: 'full',
        component: HomePage,
      },
      {
        path: 'contact',
        component: ContactPage,
      },
    ],
  },
];
