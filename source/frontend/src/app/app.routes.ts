import { Routes } from '@angular/router';
import { authGuard } from './core/guards/auth.guard';

export const routes: Routes = [
  { path: '', redirectTo: 'projects', pathMatch: 'full' },
  {
    path: 'login',
    loadChildren: () =>
      import('./features/login/login.routes').then(m => m.LOGIN_ROUTES),
  },
  {
    path: '',
    canActivate: [authGuard],
    loadComponent: () =>
      import('./layout/app-shell/app-shell.component').then(m => m.AppShellComponent),
    children: [
      {
        path: 'projects',
        loadChildren: () =>
          import('./features/projects/projects.routes').then(m => m.PROJECT_ROUTES),
      },
      {
        path: 'settings/api-tokens',
        loadComponent: () =>
          import('./features/projects/api-tokens/api-tokens.component').then(m => m.ApiTokensComponent),
      },
    ],
  },
  { path: '**', redirectTo: 'projects' },
];
