import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  OnInit,
  effect,
  inject,
  signal,
} from '@angular/core';
import { Router } from '@angular/router';
import { FormsModule } from '@angular/forms';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { CardModule } from 'primeng/card';
import { TagModule } from 'primeng/tag';
import { SkeletonModule } from 'primeng/skeleton';
import { ButtonModule } from 'primeng/button';
import { InputTextModule } from 'primeng/inputtext';
import { TextareaModule } from 'primeng/textarea';
import { ProjectService } from '../../../core/services/project.service';
import { ProjectWithTaskCount } from '../../../core/models/project.model';
import { SlidePanelComponent } from '../../../shared/components/slide-panel/slide-panel.component';
import { PanelService } from '../../../core/services/panel.service';

@Component({
  selector: 'app-project-list',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CardModule, TagModule, SkeletonModule, ButtonModule, InputTextModule, TextareaModule, FormsModule, SlidePanelComponent],
  styles: [`
    :host {
      display: block;
      padding: 1.5rem;
    }
    .project-grid {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
      gap: 1rem;
    }
    .project-card {
      cursor: pointer;
    }
    .card-footer {
      display: flex;
      justify-content: space-between;
      align-items: center;
      margin-top: 0.5rem;
    }
  `],
  template: `
    <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 1rem;">
      <h2 style="margin: 0;">Projects</h2>
      <p-button label="New Project" icon="pi pi-plus" (onClick)="openCreateDialog()" />
    </div>

    @if (loading() && projects().length === 0) {
      <div class="project-grid">
        @for (_ of [1,2,3]; track $index) {
          <p-card>
            <p-skeleton height="1.5rem" styleClass="mb-2" />
            <p-skeleton height="1rem" width="60%" />
          </p-card>
        }
      </div>
    } @else if (!loading() && projects().length === 0) {
      <div style="display: flex; flex-direction: column; align-items: center; padding: 3rem 1rem; gap: 1rem;">
        <i class="pi pi-briefcase" style="font-size: 3rem; color: var(--p-text-muted-color);"></i>
        <p style="color: var(--p-text-muted-color); margin: 0;">No projects yet.</p>
        <p-button label="Create your first project" icon="pi pi-plus" (onClick)="openCreateDialog()" />
      </div>
    } @else {
      <div class="project-grid">
        @for (project of projects(); track project.id) {
          <div class="project-card" (click)="navigateToProject(project)">
            <p-card [header]="project.name">
              <div class="card-footer">
                <p-tag
                  [value]="project.status"
                  [severity]="project.status === 'active' ? 'success' : 'warn'"
                />
                <span>{{ project.task_count }} tasks</span>
              </div>
            </p-card>
          </div>
        }
      </div>
    }

    <app-slide-panel side="right" [isOpen]="showCreateDialog()" title="New Project" size="sm" (closed)="closeCreateDialog()">
      <div style="display: flex; flex-direction: column; gap: 1rem; padding-top: 0.5rem;">
        <div>
          <label for="projectName" style="display: block; margin-bottom: 0.25rem; font-weight: 500;">Name * <span style="font-weight: 400; color: var(--p-text-muted-color); font-size: 0.85rem;">(min. 4 characters)</span></label>
          <input pInputText id="projectName" [ngModel]="newProjectName()" (ngModelChange)="onNameChange($event)" style="width: 100%;" placeholder="My Project" />
        </div>
        <div>
          <label for="projectPrefix" style="display: block; margin-bottom: 0.25rem; font-weight: 500;">Prefix * <span style="font-weight: 400; color: var(--p-text-muted-color); font-size: 0.85rem;">(2-3 uppercase letters, e.g. MP)</span></label>
          <input pInputText id="projectPrefix" [ngModel]="newProjectPrefix()" (ngModelChange)="onPrefixChange($event)" style="width: 6rem;" maxlength="3" placeholder="MP" />
        </div>
        <div>
          <label for="projectDesc" style="display: block; margin-bottom: 0.25rem; font-weight: 500;">Description</label>
          <textarea pTextarea id="projectDesc" [(ngModel)]="newProjectDesc" rows="3" style="width: 100%;" placeholder="Optional description (Markdown)"></textarea>
        </div>
        <div style="display: flex; gap: 0.5rem; justify-content: flex-end;">
          <p-button label="Cancel" severity="secondary" (onClick)="closeCreateDialog()" />
          <p-button label="Create" icon="pi pi-check" (onClick)="createProject()" [disabled]="!isCreateValid()" [loading]="creating()" />
        </div>
      </div>
    </app-slide-panel>
  `,
})
export class ProjectListComponent implements OnInit {
  private readonly projectService = inject(ProjectService);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly panelService = inject(PanelService);

  constructor() {
    effect(() => {
      if (!this.panelService.right().isOpen) {
        this.showCreateDialog.set(false);
      }
    });
  }

  readonly loading = signal(false);
  readonly projects = signal<ProjectWithTaskCount[]>([]);
  readonly showCreateDialog = signal(false);
  readonly newProjectName = signal('');
  readonly newProjectPrefix = signal('');
  readonly newProjectDesc = signal('');
  readonly creating = signal(false);
  readonly prefixTouched = signal(false);

  openCreateDialog(): void {
    this.panelService.openRight('New Project', 'sm');
    this.showCreateDialog.set(true);
  }

  closeCreateDialog(): void {
    this.showCreateDialog.set(false);
    this.panelService.close('right');
  }

  ngOnInit(): void {
    this.loadProjects();
  }

  private loadProjects(): void {
    this.loading.set(true);
    this.projectService.list()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: data => {
          this.projects.set(data);
          this.loading.set(false);
        },
        error: () => this.loading.set(false),
      });
  }

  onNameChange(value: string): void {
    this.newProjectName.set(value);
    if (!this.prefixTouched()) {
      this.newProjectPrefix.set(this.suggestPrefix(value));
    }
  }

  onPrefixChange(value: string): void {
    this.prefixTouched.set(true);
    this.newProjectPrefix.set(value.toUpperCase().replace(/[^A-Z]/g, '').slice(0, 3));
  }

  private suggestPrefix(name: string): string {
    const letters = name.replace(/[^a-zA-Z]/g, '').toUpperCase();
    return letters.slice(0, 2) || '';
  }

  isCreateValid(): boolean {
    const name = this.newProjectName().trim();
    const prefix = this.newProjectPrefix().trim();
    return name.length >= 4 && /^[A-Z]{2,3}$/.test(prefix);
  }

  createProject(): void {
    const name = this.newProjectName().trim();
    const prefix = this.newProjectPrefix().trim();
    if (!this.isCreateValid()) return;
    this.creating.set(true);
    this.projectService.create(name, prefix, this.newProjectDesc().trim())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (project) => {
          this.creating.set(false);
          this.closeCreateDialog();
          this.newProjectName.set('');
          this.newProjectPrefix.set('');
          this.newProjectDesc.set('');
          this.prefixTouched.set(false);
          this.router.navigate(['/projects', project.slug]);
        },
        error: () => this.creating.set(false),
      });
  }

  navigateToProject(project: ProjectWithTaskCount): void {
    this.router.navigate(['/projects', project.slug]);
  }
}
