import { Routes } from '@angular/router';

export const PROJECT_ROUTES: Routes = [
  {
    path: '',
    loadComponent: () =>
      import('./project-list/project-list.component').then(m => m.ProjectListComponent),
  },
  {
    path: ':slug',
    loadComponent: () =>
      import('./project-dashboard/project-dashboard.component').then(
        m => m.ProjectDashboardComponent
      ),
  },
  {
    path: ':slug/custom-fields',
    loadComponent: () =>
      import('./custom-fields/custom-fields.component').then(m => m.CustomFieldsComponent),
  },
  {
    path: ':slug/settings/api-tokens',
    loadComponent: () =>
      import('./api-tokens/api-tokens.component').then(m => m.ApiTokensComponent),
  },
  {
    path: ':slug/tasks/:taskNumber',
    loadComponent: () =>
      import('./task-detail/task-detail.component').then(m => m.TaskDetailComponent),
  },
  {
    path: ':slug/tasks/:taskNumber/diff/:fieldId',
    loadComponent: () =>
      import('./diff-viewer-page/diff-viewer-page.component').then(m => m.DiffViewerPageComponent),
  },
];
