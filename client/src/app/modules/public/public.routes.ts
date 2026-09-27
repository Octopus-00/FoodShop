import { Routes } from '@angular/router';

import { PublicLayout } from '../../layouts/public-layout/public-layout';
import { HomePage } from './pages/home/home';
import { ContactPage } from './pages/contact/contact';

/**
 * Routes publiques accessibles sans session.
 * `PublicLayout` fournit leur cadre commun et rend Home ou Contact dans son `router-outlet`.
 */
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
