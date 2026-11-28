import { ChangeDetectionStrategy, Component } from '@angular/core';

@Component({
  selector: 'app-project-list',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: '<h1>Projects</h1><p>Project list coming in Phase 5.</p>',
})
export class ProjectListComponent {}
