import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  effect,
  inject,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { DatePipe } from '@angular/common';
import { FormsModule, ReactiveFormsModule, FormBuilder, Validators } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { SkeletonModule } from 'primeng/skeleton';
import { BreadcrumbModule } from 'primeng/breadcrumb';
import { TimelineModule } from 'primeng/timeline';
import { SelectModule } from 'primeng/select';
import { MultiSelectModule } from 'primeng/multiselect';
import { TagModule } from 'primeng/tag';
import { ButtonModule } from 'primeng/button';
import { InputTextModule } from 'primeng/inputtext';
import { InputNumberModule } from 'primeng/inputnumber';
import { AutoCompleteModule } from 'primeng/autocomplete';
import { DividerModule } from 'primeng/divider';
import { ConfirmDialogModule } from 'primeng/confirmdialog';
import { SlidePanelComponent } from '../../../shared/components/slide-panel/slide-panel.component';
import { PanelService } from '../../../core/services/panel.service';
import { TooltipModule } from 'primeng/tooltip';
import { ConfirmationService, MessageService } from 'primeng/api';
import { AutoCompleteCompleteEvent } from 'primeng/autocomplete';
import { MarkdownModule } from 'ngx-markdown';
import { TaskCopyComponent } from './task-copy/task-copy.component';
import { TaskTimeTrackingComponent } from './task-time-tracking/task-time-tracking.component';
import { TaskService } from '../../../core/services/task.service';
import { MilestoneService } from '../../../core/services/milestone.service';
import { LabelService } from '../../../core/services/label.service';
import { ProjectService } from '../../../core/services/project.service';
import { CustomFieldService } from '../../../core/services/custom-field.service';
import { Task, TaskDetail, TaskPriority, TaskStatus } from '../../../core/models/task.model';
import { Milestone } from '../../../core/models/milestone.model';
import { Label } from '../../../core/models/label.model';
import { Project } from '../../../core/models/project.model';
import { CustomFieldDefinition, CustomFieldValue } from '../../../core/models/custom-field.model';

@Component({
  selector: 'app-task-detail',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    SkeletonModule,
    BreadcrumbModule,
    TimelineModule,
    SelectModule,
    MultiSelectModule,
    TagModule,
    ButtonModule,
    InputTextModule,
    InputNumberModule,
    AutoCompleteModule,
    DividerModule,
    ConfirmDialogModule,
    SlidePanelComponent,
    TooltipModule,
    MarkdownModule,
    FormsModule,
    ReactiveFormsModule,
    RouterLink,
    DatePipe,
    TaskCopyComponent,
    TaskTimeTrackingComponent,
  ],
  providers: [ConfirmationService],
  styles: [`
    :host { display: block; padding: 1.5rem; max-width: 960px; }
    .metadata-bar { display: flex; gap: 1.5rem; align-items: center; flex-wrap: wrap; margin: 1rem 0; }
    .metadata-item { display: flex; flex-direction: column; gap: 0.25rem; }
    .metadata-label { font-size: 0.75rem; color: var(--p-text-muted-color); text-transform: uppercase; }
    .description-section { margin: 1.5rem 0; }
    .children-section { margin: 1.5rem 0; }
    .child-item { display: flex; align-items: center; gap: 0.5rem; padding: 0.5rem 0; border-bottom: 1px solid var(--p-surface-200); }
    .history-section { margin: 1.5rem 0; }
    .old-value { text-decoration: line-through; opacity: 0.6; }
    .title-text { cursor: pointer; margin: 0; }

    @media (max-width: 767px) {
      :host { padding: 1rem; }
      .metadata-bar { flex-direction: column; gap: 0.75rem; }
      .metadata-item { width: 100%; }
      .child-item { flex-wrap: wrap; }
    }
  `],
  template: `
    @if (loading() && !task()) {
      <p-skeleton height="2rem" width="40%" styleClass="mb-3" />
      <div style="display: flex; gap: 1.5rem; margin: 1rem 0;">
        <p-skeleton height="1.5rem" width="80px" />
        <p-skeleton height="1.5rem" width="80px" />
        <p-skeleton height="1.5rem" width="100px" />
      </div>
      <p-skeleton height="8rem" styleClass="mt-3" />
    } @else if (notFound()) {
      <div style="display: flex; flex-direction: column; align-items: center; padding: 3rem 1rem; gap: 1rem;">
        <i class="pi pi-exclamation-circle" style="font-size: 3rem; color: var(--p-text-muted-color);"></i>
        <p style="color: var(--p-text-muted-color); margin: 0;">Task not found.</p>
      </div>
    } @else if (task(); as t) {
      <!-- Breadcrumbs -->
      <p-breadcrumb [model]="breadcrumbItems()" [home]="homeBreadcrumb" />

      <!-- Title -->
      <div style="margin-top: 1rem;">
        @if (editingTitle()) {
          <input
            pInputText
            [ngModel]="pendingTitle()"
            (ngModelChange)="pendingTitle.set($event)"
            (keydown.enter)="saveTitle()"
            (keydown.escape)="editingTitle.set(false)"
            (blur)="saveTitle()"
            style="font-size: 1.5rem; width: 100%;"
          />
        } @else {
          <div style="display: flex; align-items: center; gap: 0.75rem;">
            @if (isArchived()) {
              <h1 style="flex: 1; margin: 0;"><span style="color: var(--p-text-muted-color); font-weight: 400;">{{ project()?.prefix }}-{{ t.task_number }}</span> {{ t.title }}</h1>
              <app-task-copy [task]="t" [definitions]="customFieldDefs()" [prefix]="project()?.prefix ?? ''" />
            } @else {
              <h1 class="title-text" style="flex: 1; margin: 0;" (click)="startEditTitle()"><span style="color: var(--p-text-muted-color); font-weight: 400;">{{ project()?.prefix }}-{{ t.task_number }}</span> {{ t.title }}</h1>
              <app-task-copy [task]="t" [definitions]="customFieldDefs()" [prefix]="project()?.prefix ?? ''" />
              <p-button icon="pi pi-trash" severity="danger" [outlined]="true" [rounded]="true" (onClick)="confirmDeleteTask()" pTooltip="Delete task" tooltipPosition="top" />
            }
          </div>
        }
      </div>

      <!-- Metadata bar -->
      <div class="metadata-bar">
        <!-- Status -->
        <div class="metadata-item">
          <span class="metadata-label">Status</span>
          @if (editingStatus()) {
            <p-select
              [ngModel]="t.status"
              (ngModelChange)="saveStatus($event)"
              [options]="statusOptions"
              (onHide)="editingStatus.set(false)"
            />
          } @else {
            @if (isArchived()) {
              <p-tag [value]="t.status" [severity]="getStatusSeverity(t.status)" [style]="getStatusStyle(t.status)" />
            } @else {
              <p-tag
                [value]="t.status"
                [severity]="getStatusSeverity(t.status)"
                [style]="getStatusStyle(t.status) ?? {'cursor': 'pointer'}"
                (click)="editingStatus.set(true)"
              />
            }
          }
          @if (showCRRound()) {
            <span style="font-size: 0.75rem; color: var(--p-text-muted-color); margin-top: 0.25rem;">CR Round: {{ t.cr_round }}/{{ project()?.cr_round_limit ?? 5 }}</span>
          }
        </div>

        <!-- Priority -->
        <div class="metadata-item">
          <span class="metadata-label">Priority</span>
          @if (editingPriority()) {
            <p-select
              [ngModel]="t.priority"
              (ngModelChange)="savePriority($event)"
              [options]="priorityOptions"
              (onHide)="editingPriority.set(false)"
            />
          } @else {
            @if (isArchived()) {
              <p-tag [value]="t.priority" [severity]="getPrioritySeverity(t.priority)" />
            } @else {
              <p-tag
                [value]="t.priority"
                [severity]="getPrioritySeverity(t.priority)"
                style="cursor: pointer;"
                (click)="editingPriority.set(true)"
              />
            }
          }
        </div>

        <!-- Milestone -->
        <div class="metadata-item">
          <span class="metadata-label">Milestone</span>
          @if (editingMilestone()) {
            <p-select
              [ngModel]="t.milestone_id"
              (ngModelChange)="saveMilestone($event)"
              [options]="milestoneOptions()"
              (onHide)="editingMilestone.set(false)"
            />
          } @else {
            @if (isArchived()) {
              <span>{{ getMilestoneName(t.milestone_id) }}</span>
            } @else {
              <span style="cursor: pointer;" (click)="editingMilestone.set(true)">
                {{ getMilestoneName(t.milestone_id) }}
              </span>
            }
          }
        </div>

        <!-- Dates -->
        <div class="metadata-item">
          <span class="metadata-label">Created</span>
          <span>{{ t.created_at | date:'dd.MM.yyyy' }}</span>
        </div>
        <div class="metadata-item">
          <span class="metadata-label">Updated</span>
          <span>{{ t.updated_at | date:'dd.MM.yyyy' }}</span>
        </div>
      </div>

      <!-- Labels -->
      <div class="metadata-bar">
        <div class="metadata-item">
          <span class="metadata-label">Labels</span>
          @if (!isArchived()) {
            <p-multiselect
              [options]="labelOptions()"
              [ngModel]="taskLabelIds()"
              (ngModelChange)="onLabelChange($event)"
              optionLabel="label"
              optionValue="value"
              placeholder="Select labels"
              display="chip"
              [style]="{'min-width': '200px'}"
            />
          }
        </div>
      </div>

      @if (t.labels && t.labels.length > 0) {
        <div style="display: flex; gap: 0.35rem; flex-wrap: wrap; margin-bottom: 1rem;">
          @for (label of t.labels; track label.id) {
            @if (isArchived()) {
              <p-tag
                [value]="label.name"
                [style]="{'background-color': label.color, 'color': '#fff'}"
              />
            } @else {
              <p-tag
                [value]="label.name"
                [style]="{'background-color': label.color, 'color': '#fff', 'cursor': 'pointer'}"
                (click)="removeLabel(label.id)"
              />
            }
          }
        </div>
      }

      <!-- Time Tracking section -->
      <app-task-time-tracking [taskId]="t.id" [initialSummary]="t.time_summary ?? null" />

      <!-- Custom Fields section (per D-08: below labels, above description) -->
      @if (customFieldRows().length > 0) {
        <p-divider />
        <div>
          <h3 style="margin: 0 0 0.75rem 0;">Custom Fields</h3>
          @for (row of customFieldRows(); track row.def.id) {
            <div style="display: flex; align-items: flex-start; gap: 0.75rem; padding: 0.5rem 0; border-bottom: 1px solid var(--p-surface-200);">
              <span class="metadata-label" style="min-width: 120px; padding-top: 0.25rem;">{{ row.def.name }}</span>
              <div style="flex: 1;">
                @if (editingFieldId() === row.def.id) {
                  @switch (row.def.field_type) {
                    @case ('text') {
                      <input
                        pInputText
                        [ngModel]="pendingFieldValue()"
                        (ngModelChange)="pendingFieldValue.set($event)"
                        (blur)="saveTextField(row.def.id)"
                        (keydown.enter)="saveTextField(row.def.id)"
                        (keydown.escape)="cancelEditField()"
                        style="width: 100%;"
                      />
                    }
                    @case ('number') {
                      <p-inputnumber
                        [ngModel]="pendingFieldValue() !== '' ? +pendingFieldValue() : null"
                        (ngModelChange)="pendingFieldValue.set($event !== null ? '' + $event : '')"
                        (onBlur)="saveNumberField(row.def.id)"
                        [useGrouping]="false"
                        style="width: 100%;"
                      />
                    }
                    @case ('range') {
                      <div style="display: flex; gap: 0.5rem; align-items: center;">
                        <p-inputnumber
                          [ngModel]="pendingRangeMin()"
                          (ngModelChange)="pendingRangeMin.set($event)"
                          (onBlur)="saveRangeField(row.def.id)"
                          placeholder="Min"
                          [useGrouping]="false"
                          style="width: 100px;"
                        />
                        <span>-</span>
                        <p-inputnumber
                          [ngModel]="pendingRangeMax()"
                          (ngModelChange)="pendingRangeMax.set($event)"
                          (onBlur)="saveRangeField(row.def.id)"
                          placeholder="Max"
                          [useGrouping]="false"
                          style="width: 100px;"
                        />
                      </div>
                    }
                    @case ('select') {
                      <p-select
                        [ngModel]="pendingFieldValue()"
                        (ngModelChange)="saveSelectField(row.def.id, $event)"
                        [options]="row.def.options ?? []"
                        placeholder="Select..."
                        (onHide)="cancelEditField()"
                        style="width: 100%;"
                      />
                    }
                    @case ('multi_select') {
                      <p-multiselect
                        [ngModel]="pendingMultiSelectValue()"
                        (ngModelChange)="pendingMultiSelectValue.set($event); saveMultiSelectField(row.def.id)"
                        [options]="row.def.options ?? []"
                        placeholder="Select..."
                        display="chip"
                        style="width: 100%;"
                      />
                    }
                    @case ('markdown') {
                      <div>
                        <textarea
                          [ngModel]="pendingMarkdownValue()"
                          (ngModelChange)="pendingMarkdownValue.set($event)"
                          rows="6"
                          style="width: 100%; font-family: monospace; padding: 0.5rem; border: 1px solid var(--p-surface-300); border-radius: 4px; margin-bottom: 0.5rem;"
                        ></textarea>
                        <div style="display: flex; gap: 0.5rem;">
                          <p-button label="Save" size="small" (onClick)="saveMarkdownField(row.def.id)" />
                          <p-button label="Cancel" size="small" severity="secondary" (onClick)="cancelEditField()" />
                        </div>
                      </div>
                    }
                  }
                } @else if (row.def.field_type === 'diff') {
                  <!-- Diff field — rendered separately (not editable via inline edit) -->
                  @if (row.value) {
                    <div style="display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap;">
                      <span style="font-size: 0.85rem; color: var(--p-text-muted-color);">
                        <i class="pi pi-file-edit"></i>
                        {{ row.value.diff_meta?.files_changed ?? 0 }} file(s),
                        <span style="color: #22c55e;">+{{ row.value.diff_meta?.additions ?? 0 }}</span>
                        <span style="color: #ef4444;"> -{{ row.value.diff_meta?.deletions ?? 0 }}</span>
                        <span style="margin-left: 0.25rem;">v{{ row.value.diff_meta?.current_version }}</span>
                      </span>
                      @if (!isArchived()) {
                        <p-button label="View" size="small" [text]="true" (onClick)="openDiffViewer(row.value)" />
                        <p-button label="Edit" size="small" [text]="true" severity="secondary" (onClick)="openDiffViewer(row.value, true)" />
                        <p-button icon="pi pi-copy" size="small" [text]="true" severity="secondary" (onClick)="copyDiff(row.value)" pTooltip="Copy diff" />
                      } @else {
                        <p-button label="View" size="small" [text]="true" (onClick)="openDiffViewer(row.value)" />
                      }
                    </div>
                  } @else {
                    @if (!isArchived()) {
                      <p-button label="Add Diff" icon="pi pi-plus" size="small" [text]="true"
                        (onClick)="openDiffViewerForDef(row.def.id, row.def.name)" />
                    } @else {
                      <span style="color: var(--p-text-muted-color); font-style: italic;">Not set</span>
                    }
                  }
                } @else {
                  @if (row.value) {
                    @if (row.def.field_type === 'markdown') {
                      <div>
                        <div style="cursor: pointer;" (click)="isArchived() ? null : startEditField(row.def, row.value)">
                          <markdown [data]="row.value.value" />
                        </div>
                        @if (!isArchived()) {
                          <div style="margin-top: 0.25rem;">
                            <p-button label="History" size="small" [text]="true" severity="secondary"
                              (onClick)="openMarkdownHistory(row.def.id)" />
                          </div>
                        }
                        @if (markdownVersionsFieldId() === row.def.id) {
                          <div style="margin-top: 0.5rem; border: 1px solid var(--p-surface-200); border-radius: 4px; padding: 0.5rem;">
                            <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 0.5rem;">
                              <span style="font-size: 0.8rem; font-weight: 600;">Version History</span>
                              <p-button icon="pi pi-times" size="small" [text]="true" severity="secondary"
                                (onClick)="markdownVersionsFieldId.set(null)" />
                            </div>
                            @if (markdownVersionsLoading()) {
                              <span style="font-size: 0.8rem; color: var(--p-text-muted-color);">Loading...</span>
                            } @else {
                              @for (v of markdownVersions(); track v.id) {
                                <div style="display: flex; align-items: center; justify-content: space-between; padding: 0.25rem 0; border-bottom: 1px solid var(--p-surface-100);">
                                  <span style="font-size: 0.8rem;">v{{ v.version_number }} — {{ v.created_by }} ({{ v.created_at | date:'dd.MM.yyyy HH:mm' }})</span>
                                  <p-button label="Restore" size="small" [text]="true"
                                    (onClick)="restoreMarkdownVersion(row.def.id, v.id)" />
                                </div>
                              } @empty {
                                <span style="font-size: 0.8rem; color: var(--p-text-muted-color);">No versions yet</span>
                              }
                            }
                          </div>
                        }
                      </div>
                    } @else {
                      <span
                        [style.cursor]="isArchived() ? 'default' : 'pointer'"
                        (click)="isArchived() ? null : startEditField(row.def, row.value)"
                      >{{ displayFieldValue(row.def, row.value) }}</span>
                    }
                  } @else {
                    @if (isArchived()) {
                      <span style="color: var(--p-text-muted-color); font-style: italic;">Not set</span>
                    } @else {
                      <span
                        style="color: var(--p-text-muted-color); cursor: pointer; font-style: italic;"
                        (click)="startEditField(row.def, null)"
                      >Not set</span>
                    }
                  }
                }
              </div>
            </div>
          }
        </div>
      }

      <!-- Depends on section (per D-01, D-03, D-04, D-06, D-07, D-08, D-09) -->
      <p-divider />
      <div>
        <h3 style="margin: 0 0 0.75rem 0;">
          Depends on @if (t.dependencies && t.dependencies.length > 0) { ({{ t.dependencies.length }}) }
        </h3>
        @for (dep of t.dependencies; track dep.id) {
          <div style="display: flex; align-items: center; gap: 0.5rem; padding: 0.4rem 0; border-bottom: 1px solid var(--p-surface-200);">
            <a [routerLink]="['/projects', projectSlug, 'tasks', (project()?.prefix ?? '') + '-' + dep.task_number]"
               style="flex: 1; text-decoration: none; color: inherit;">
              {{ project()?.prefix }}-{{ dep.task_number }} {{ dep.title }}
            </a>
            <p-tag [value]="dep.status" [severity]="getStatusSeverity(dep.status)" />
            @if (!isArchived()) {
              <p-button icon="pi pi-times" severity="danger" [text]="true" size="small"
                        (onClick)="onRemoveDependency(dep.id)" />
            }
          </div>
        } @empty {
          <p style="color: var(--p-text-muted-color); font-style: italic;">No dependencies</p>
        }

        @if (!isArchived()) {
          @if (!showAddDependency()) {
            <p-button label="+ Add dependency" severity="secondary" size="small" [text]="true"
                      [style]="{'margin-top': '0.5rem'}"
                      (onClick)="showAddDependency.set(true)" />
          } @else {
            <p-autocomplete
              [ngModel]="dependencySearchQuery()"
              (ngModelChange)="dependencySearchQuery.set($event)"
              [suggestions]="dependencySearchResults()"
              (completeMethod)="searchDependencies($event)"
              (onSelect)="onDependencySelect($event)"
              field="title"
              placeholder="Search by title or task number..."
              [forceSelection]="true"
              style="margin-top: 0.5rem; width: 100%;"
            />
          }
        }
      </div>

      <!-- Blocks section (read-only, per D-02, D-04, D-05) -->
      <p-divider />
      <div>
        <h3 style="margin: 0 0 0.75rem 0;">
          Blocks @if (t.dependents && t.dependents.length > 0) { ({{ t.dependents.length }}) }
        </h3>
        @for (dep of t.dependents; track dep.id) {
          <div style="display: flex; align-items: center; gap: 0.5rem; padding: 0.4rem 0; border-bottom: 1px solid var(--p-surface-200);">
            <a [routerLink]="['/projects', projectSlug, 'tasks', (project()?.prefix ?? '') + '-' + dep.task_number]"
               style="flex: 1; text-decoration: none; color: inherit;">
              {{ project()?.prefix }}-{{ dep.task_number }} {{ dep.title }}
            </a>
            <p-tag [value]="dep.status" [severity]="getStatusSeverity(dep.status)" />
          </div>
        } @empty {
          <p style="color: var(--p-text-muted-color); font-style: italic;">No blocked tasks</p>
        }
      </div>

      <p-divider />

      <!-- Description -->
      <div class="description-section">
        <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 0.75rem;">
          <h3 style="margin: 0;">Description</h3>
          @if (editingDescription()) {
            <div style="display: flex; gap: 0.5rem;">
              <p-button label="Save" size="small" (onClick)="saveDescription()" />
              <p-button label="Cancel" size="small" severity="secondary" (onClick)="editingDescription.set(false)" />
            </div>
          } @else if (!isArchived()) {
            <p-button label="Edit" size="small" severity="secondary" (onClick)="startEditDescription()" />
          }
        </div>

        @if (editingDescription()) {
          <textarea
            [ngModel]="pendingDescription()"
            (ngModelChange)="pendingDescription.set($event)"
            rows="10"
            class="w-full"
            style="width: 100%; font-family: monospace; padding: 0.5rem; border: 1px solid var(--p-surface-300); border-radius: 4px;"
          ></textarea>
        } @else {
          @if (t.description) {
            <markdown [data]="t.description" />
          } @else {
            <p style="color: var(--p-text-muted-color); font-style: italic;">No description yet. Click Edit to add one.</p>
          }
        }
      </div>

      <p-divider />

      <!-- Children -->
      <div class="children-section">
        <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 0.75rem;">
          <h3 style="margin: 0;">Sub-tasks ({{ t.children_count }})</h3>
          @if (!isArchived()) {
            <p-button label="Add Sub-task" size="small" icon="pi pi-plus" (onClick)="openAddSubtask()" />
          }
        </div>

        @for (child of t.children; track child.id) {
          <div class="child-item">
            <a [routerLink]="['/projects', projectSlug, 'tasks', (project()?.prefix ?? '') + '-' + child.task_number]" style="flex: 1; text-decoration: none; color: inherit;">
              <span style="color: var(--p-text-muted-color); font-size: 0.85rem; margin-right: 0.35rem;">{{ project()?.prefix }}-{{ child.task_number }}</span>{{ child.title }}
            </a>
            <p-tag [value]="child.status" [severity]="getStatusSeverity(child.status)" />
            <p-tag [value]="child.priority" [severity]="getPrioritySeverity(child.priority)" />
          </div>
        } @empty {
          <p style="color: var(--p-text-muted-color); font-style: italic;">No sub-tasks yet.</p>
        }
      </div>

      <p-divider />

      <!-- History timeline -->
      <div class="history-section">
        <h3>Change History</h3>
        @if (!t.history || t.history.length === 0) {
          <p style="color: var(--p-text-muted-color); font-style: italic;">No changes recorded yet.</p>
        } @else {
          <p-timeline [value]="t.history ?? []" align="left">
            <ng-template pTemplate="marker" let-entry>
              <span
                [style.background-color]="entry.changed_by === 'user' ? 'var(--p-primary-color)' : '#94a3b8'"
                style="width: 12px; height: 12px; border-radius: 50%; display: inline-block;"
              ></span>
            </ng-template>
            <ng-template pTemplate="content" let-entry>
              <div>
                <strong>{{ entry.field_name }}</strong>:
                <span class="old-value">{{ entry.old_value ?? '(empty)' }}</span>
                <span> → </span>
                <span>{{ entry.new_value ?? '(empty)' }}</span>
                <br />
                <small>{{ entry.created_at | date:'dd.MM.yyyy HH:mm:ss' }} by <strong>{{ entry.changed_by }}</strong></small>
              </div>
            </ng-template>
          </p-timeline>
        }
      </div>
    }

    <p-confirmDialog />

    <!-- Add Sub-task slide panel -->
    <app-slide-panel side="right" [isOpen]="addSubtaskVisible()" title="Add Sub-task" size="sm" (closed)="closeAddSubtask()">
      <form [formGroup]="addSubtaskForm" (ngSubmit)="submitAddSubtask()">
        <div style="display: flex; flex-direction: column; gap: 1rem;">
          <div>
            <label for="subtask-title" style="display: block; margin-bottom: 0.25rem;">Title *</label>
            <input id="subtask-title" pInputText formControlName="title" style="width: 100%;" />
          </div>
          <div>
            <label for="subtask-status" style="display: block; margin-bottom: 0.25rem;">Status</label>
            <p-select id="subtask-status" formControlName="status" [options]="statusOptions" style="width: 100%;" />
          </div>
          <div>
            <label for="subtask-priority" style="display: block; margin-bottom: 0.25rem;">Priority</label>
            <p-select id="subtask-priority" formControlName="priority" [options]="priorityOptions" style="width: 100%;" />
          </div>
        </div>
        <div style="display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 1rem;">
          <p-button label="Cancel" severity="secondary" (onClick)="closeAddSubtask()" />
          <p-button label="Create" type="submit" [disabled]="addSubtaskForm.invalid" />
        </div>
      </form>
    </app-slide-panel>
  `,
})
export class TaskDetailComponent {
  private readonly taskService = inject(TaskService);
  private readonly milestoneService = inject(MilestoneService);
  private readonly labelService = inject(LabelService);
  private readonly projectService = inject(ProjectService);
  private readonly customFieldService = inject(CustomFieldService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly fb = inject(FormBuilder);
  private readonly confirmationService = inject(ConfirmationService);
  private readonly messageService = inject(MessageService);
  readonly panelService = inject(PanelService);

  projectSlug = '';
  projectId = '';
  taskNumber = 0;

  readonly loading = signal(false);
  readonly notFound = signal(false);
  readonly task = signal<TaskDetail | null>(null);
  readonly project = signal<Project | null>(null);
  readonly isArchived = computed(() => this.project()?.status === 'archived');
  readonly milestones = signal<Milestone[]>([]);
  readonly labels = signal<Label[]>([]);
  readonly taskLabelIds = signal<string[]>([]);

  // Custom fields state
  readonly customFieldDefs = signal<CustomFieldDefinition[]>([]);
  readonly editingFieldId = signal<string | null>(null);
  readonly pendingFieldValue = signal<string>('');
  readonly pendingRangeMin = signal<number | null>(null);
  readonly pendingRangeMax = signal<number | null>(null);
  readonly pendingMultiSelectValue = signal<string[]>([]);
  readonly pendingMarkdownValue = signal<string>('');

  // Markdown version history state
  readonly markdownVersionsFieldId = signal<string | null>(null);
  readonly markdownVersions = signal<import('../../../core/models/custom-field.model').DiffVersionMeta[]>([]);
  readonly markdownVersionsLoading = signal(false);

  // Dependency management state
  readonly showAddDependency = signal(false);
  readonly dependencySearchResults = signal<Task[]>([]);
  readonly dependencySearchQuery = signal<string | Task | null>(null);

  readonly customFieldRows = computed(() => {
    const defs = this.customFieldDefs();
    const values = this.task()?.custom_fields ?? [];
    return defs
      .slice()
      .sort((a, b) => a.sort_order - b.sort_order)
      .map(def => ({
        def,
        value: values.find(v => v.field_id === def.id) ?? null,
      }));
  });

  // Editing state signals
  readonly editingTitle = signal(false);
  readonly editingStatus = signal(false);
  readonly editingPriority = signal(false);
  readonly editingMilestone = signal(false);
  readonly editingDescription = signal(false);
  readonly pendingTitle = signal('');
  readonly pendingDescription = signal('');

  // Add subtask dialog
  readonly addSubtaskVisible = signal(false);
  readonly addSubtaskForm = this.fb.nonNullable.group({
    title: ['', Validators.required],
    status: ['todo'],
    priority: ['medium'],
  });

  readonly homeBreadcrumb = { icon: 'pi pi-home', routerLink: ['/projects'] };

  readonly breadcrumbItems = computed(() => {
    const t = this.task();
    if (!t) return [];
    return t.breadcrumbs.map(b => ({
      label: this.project()?.prefix + '-' + b.task_number + ' ' + b.title,
      routerLink: ['/projects', this.projectSlug, 'tasks', `${this.project()?.prefix}-${b.task_number}`],
    }));
  });

  readonly milestoneOptions = computed(() => {
    return [
      { label: 'None', value: null },
      ...this.milestones().map(m => ({ label: m.name, value: m.id })),
    ];
  });

  readonly labelOptions = computed(() =>
    this.labels().map(l => ({ label: l.name, value: l.id }))
  );

  // CR Round display: shown when status is in_review, changes_requested, or approved.
  readonly showCRRound = computed(() => {
    const t = this.task();
    return t != null && ['in_review', 'changes_requested', 'approved'].includes(t.status);
  });

  readonly statusOptions = [
    { label: 'Backlog', value: 'backlog' },
    { label: 'Todo', value: 'todo' },
    { label: 'In Progress', value: 'in_progress' },
    { label: 'In Review', value: 'in_review' },
    { label: 'Changes Requested', value: 'changes_requested' },
    { label: 'Approved', value: 'approved' },
    { label: 'Done', value: 'done' },
    { label: 'Cancelled', value: 'cancelled' },
  ];

  readonly priorityOptions = [
    { label: 'Urgent', value: 'urgent' },
    { label: 'High', value: 'high' },
    { label: 'Medium', value: 'medium' },
    { label: 'Low', value: 'low' },
    { label: 'None', value: 'none' },
  ];

  constructor() {
    effect(() => {
      if (!this.panelService.right().isOpen) {
        this.addSubtaskVisible.set(false);
      }
    });

    this.route.paramMap
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(params => {
        const newSlug = params.get('slug') ?? '';
        const rawTaskNumber = params.get('taskNumber') ?? '0';
        // Accept both "PO-2" and bare "2" for backwards compatibility
        const newTaskNumber = parseInt(rawTaskNumber.includes('-') ? rawTaskNumber.split('-').pop() ?? '0' : rawTaskNumber, 10);
        const slugChanged = newSlug !== this.projectSlug;
        this.projectSlug = newSlug;
        this.taskNumber = newTaskNumber;

        this.editingTitle.set(false);
        this.editingStatus.set(false);
        this.editingPriority.set(false);
        this.editingMilestone.set(false);
        this.editingDescription.set(false);
        this.notFound.set(false);
        this.showAddDependency.set(false);
        this.dependencySearchQuery.set(null);
        this.reloadTask();

        if (slugChanged && this.projectSlug) {
          this.projectService.getById(this.projectSlug)
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe(p => {
              this.project.set(p);
              this.projectId = p.id;
              this.milestoneService
                .listForProject(p.id)
                .pipe(takeUntilDestroyed(this.destroyRef))
                .subscribe(ms => this.milestones.set(ms));
              this.customFieldService.listForProject(p.id)
                .pipe(takeUntilDestroyed(this.destroyRef))
                .subscribe(defs => this.customFieldDefs.set(defs));
            });
        }
      });
  }

  reloadTask(): void {
    if (!this.projectSlug || !this.taskNumber) return;
    this.loading.set(true);
    this.taskService
      .getByProjectAndNumber(this.projectSlug, this.taskNumber)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: detail => {
          this.loading.set(false);
          this.task.set(detail);
          // Keep projectId (UUID) in sync from the loaded task
          this.projectId = detail.project_id;
          this.taskLabelIds.set(detail.labels?.map(l => l.id) ?? []);
          this.labelService.listForProject(detail.project_id)
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe(labels => this.labels.set(labels));
          this.customFieldService.listForProject(detail.project_id)
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe(defs => this.customFieldDefs.set(defs));
        },
        error: (err) => {
          this.loading.set(false);
          if (err.status === 404) {
            this.notFound.set(true);
          }
        },
      });
  }

  startEditTitle(): void {
    this.pendingTitle.set(this.task()?.title ?? '');
    this.editingTitle.set(true);
  }

  saveTitle(): void {
    const pending = this.pendingTitle();
    const current = this.task()?.title;
    if (!pending || pending === current) {
      this.editingTitle.set(false);
      return;
    }
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.taskService
      .update(taskId, { title: pending })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.editingTitle.set(false);
        this.reloadTask();
      });
  }

  saveStatus(newStatus: TaskStatus): void {
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.taskService
      .update(taskId, { status: newStatus })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.editingStatus.set(false);
        this.reloadTask();
      });
  }

  savePriority(newPriority: TaskPriority): void {
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.taskService
      .update(taskId, { priority: newPriority })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.editingPriority.set(false);
        this.reloadTask();
      });
  }

  saveMilestone(milestoneId: string | null): void {
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.taskService
      .update(taskId, { milestone_id: milestoneId })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.editingMilestone.set(false);
        this.reloadTask();
      });
  }

  startEditDescription(): void {
    this.pendingDescription.set(this.task()?.description ?? '');
    this.editingDescription.set(true);
  }

  saveDescription(): void {
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.taskService
      .update(taskId, { description: this.pendingDescription() })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.editingDescription.set(false);
        this.reloadTask();
      });
  }

  openAddSubtask(): void {
    this.addSubtaskForm.reset({ title: '', status: 'todo', priority: 'medium' });
    this.addSubtaskVisible.set(true);
    this.panelService.openRight('Add Sub-task', 'sm');
  }

  closeAddSubtask(): void {
    this.addSubtaskVisible.set(false);
    this.panelService.close('right');
  }

  submitAddSubtask(): void {
    if (this.addSubtaskForm.invalid) return;
    const t = this.task();
    if (!t) return;
    const { title, status, priority } = this.addSubtaskForm.getRawValue();
    this.taskService
      .create({
        project_id: t.project_id,
        parent_id: t.id,
        title,
        status: status as TaskStatus,
        priority: priority as TaskPriority,
        description: '',
      })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.closeAddSubtask();
        this.reloadTask();
      });
  }

  onLabelChange(labelIds: string[]): void {
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.taskLabelIds.set(labelIds);
    this.labelService.setTaskLabels(taskId, labelIds)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.reloadTask());
  }

  removeLabel(labelId: string): void {
    const current = this.taskLabelIds();
    const updated = current.filter(id => id !== labelId);
    this.onLabelChange(updated);
  }

  confirmDeleteTask(): void {
    this.confirmationService.confirm({
      message: 'Are you sure you want to delete this task?',
      accept: () => this.deleteTask(),
    });
  }

  deleteTask(): void {
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.taskService.delete(taskId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.router.navigate(['/projects', this.projectSlug]);
      });
  }

  startEditField(def: CustomFieldDefinition, value: CustomFieldValue | null): void {
    this.editingFieldId.set(def.id);
    const raw = value?.value ?? '';

    switch (def.field_type) {
      case 'text':
      case 'number':
        this.pendingFieldValue.set(raw);
        break;
      case 'markdown':
        this.pendingMarkdownValue.set(raw);
        break;
      case 'range': {
        try {
          const parsed = raw ? JSON.parse(raw) : { min: null, max: null };
          this.pendingRangeMin.set(parsed.min ?? null);
          this.pendingRangeMax.set(parsed.max ?? null);
        } catch {
          this.pendingRangeMin.set(null);
          this.pendingRangeMax.set(null);
        }
        break;
      }
      case 'select':
        this.pendingFieldValue.set(raw);
        break;
      case 'multi_select': {
        try {
          this.pendingMultiSelectValue.set(raw ? JSON.parse(raw) : []);
        } catch {
          this.pendingMultiSelectValue.set([]);
        }
        break;
      }
    }
  }

  saveFieldValue(fieldId: string, value: string): void {
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.customFieldService.setValues(taskId, [{ field_id: fieldId, value }])
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.editingFieldId.set(null);
        this.reloadTask();
      });
  }

  saveTextField(fieldId: string): void {
    this.saveFieldValue(fieldId, this.pendingFieldValue());
  }

  saveNumberField(fieldId: string): void {
    this.saveFieldValue(fieldId, this.pendingFieldValue());
  }

  saveRangeField(fieldId: string): void {
    const min = this.pendingRangeMin();
    const max = this.pendingRangeMax();
    if (min !== null && max !== null && min > max) {
      return; // Client-side validation: min <= max
    }
    this.saveFieldValue(fieldId, JSON.stringify({ min, max }));
  }

  saveSelectField(fieldId: string, selectedValue: string): void {
    this.pendingFieldValue.set(selectedValue);
    this.saveFieldValue(fieldId, selectedValue);
  }

  saveMultiSelectField(fieldId: string): void {
    this.saveFieldValue(fieldId, JSON.stringify(this.pendingMultiSelectValue()));
  }

  saveMarkdownField(fieldId: string): void {
    this.saveFieldValue(fieldId, this.pendingMarkdownValue());
  }

  cancelEditField(): void {
    this.editingFieldId.set(null);
  }

  openDiffViewer(value: CustomFieldValue, editMode = false): void {
    const url = ['/projects', this.projectSlug, 'tasks', `${this.project()?.prefix}-${this.taskNumber}`, 'diff', value.field_id];
    this.router.navigate(url, editMode ? { queryParams: { edit: 'true' } } : undefined);
  }

  openDiffViewerForDef(fieldId: string, _fieldName: string): void {
    const url = ['/projects', this.projectSlug, 'tasks', `${this.project()?.prefix}-${this.taskNumber}`, 'diff', fieldId];
    this.router.navigate(url, { queryParams: { edit: 'true' } });
  }

  copyDiff(value: CustomFieldValue): void {
    if (!value.value) return;
    // value.value contains the current diff content (stored as raw text)
    navigator.clipboard.writeText(value.value).then(() => {
      this.messageService.add({ severity: 'success', summary: 'Copied', detail: 'Diff copied to clipboard' });
    });
  }

  displayFieldValue(def: CustomFieldDefinition, value: CustomFieldValue): string {
    switch (def.field_type) {
      case 'range': {
        try {
          const parsed = JSON.parse(value.value);
          return `${parsed.min ?? '?'} - ${parsed.max ?? '?'}`;
        } catch { return value.value; }
      }
      case 'multi_select': {
        try {
          const arr = JSON.parse(value.value);
          return Array.isArray(arr) ? arr.join(', ') : value.value;
        } catch { return value.value; }
      }
      default:
        return value.value;
    }
  }

  searchDependencies(event: AutoCompleteCompleteEvent): void {
    const query = event.query;
    const excluded = new Set([
      this.task()?.id,
      ...(this.task()?.dependencies ?? []).map(d => d.id),
    ]);
    this.taskService.searchInProject(this.projectId, query)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(results => {
        this.dependencySearchResults.set(results.filter(t => !excluded.has(t.id)));
      });
  }

  onDependencySelect(event: { value: Task }): void {
    const selected = event.value;
    if (!selected?.id) return;
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.taskService.addDependency(taskId, selected.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.showAddDependency.set(false);
          this.dependencySearchQuery.set(null);
          this.reloadTask();
        },
        error: (err) => {
          this.messageService.add({
            severity: 'error',
            summary: 'Cannot add dependency',
            detail: err.error?.error?.message ?? 'Failed to add dependency',
          });
        },
      });
  }

  onRemoveDependency(dependsOnId: string): void {
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.taskService.removeDependency(taskId, dependsOnId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.reloadTask());
  }

  getMilestoneName(milestoneId: string | null): string {
    if (!milestoneId) return 'None';
    const ms = this.milestones().find(m => m.id === milestoneId);
    return ms?.name ?? 'Unknown';
  }

  getStatusSeverity(status: TaskStatus): 'success' | 'info' | 'warn' | 'danger' | 'secondary' | 'contrast' {
    const map: Record<TaskStatus, 'success' | 'info' | 'warn' | 'danger' | 'secondary' | 'contrast'> = {
      backlog: 'secondary',
      todo: 'info',
      in_progress: 'warn',
      in_review: 'contrast',
      changes_requested: 'warn',
      approved: 'info',
      done: 'success',
      cancelled: 'danger',
    };
    return map[status] ?? 'secondary';
  }

  getStatusStyle(status: TaskStatus): Record<string, string> | null {
    switch (status) {
      case 'in_review': return { background: '#8b5cf6', color: 'white' };
      case 'changes_requested': return { background: '#f97316', color: 'white' };
      case 'approved': return { background: '#06b6d4', color: 'white' };
      default: return null;
    }
  }

  getPrioritySeverity(priority: TaskPriority): 'success' | 'info' | 'warn' | 'danger' | 'secondary' | 'contrast' {
    const map: Record<TaskPriority, 'success' | 'info' | 'warn' | 'danger' | 'secondary' | 'contrast'> = {
      urgent: 'danger',
      high: 'warn',
      medium: 'info',
      low: 'secondary',
      none: 'secondary',
    };
    return map[priority] ?? 'secondary';
  }

  openMarkdownHistory(fieldId: string): void {
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.markdownVersionsFieldId.set(fieldId);
    this.markdownVersionsLoading.set(true);
    this.customFieldService.listVersions(taskId, fieldId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: versions => {
          this.markdownVersions.set(versions);
          this.markdownVersionsLoading.set(false);
        },
        error: () => this.markdownVersionsLoading.set(false),
      });
  }

  restoreMarkdownVersion(fieldId: string, versionId: string): void {
    const taskId = this.task()?.id;
    if (!taskId) return;
    this.customFieldService.restoreVersion(taskId, fieldId, versionId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.markdownVersionsFieldId.set(null);
        this.markdownVersions.set([]);
        this.reloadTask();
      });
  }
}
