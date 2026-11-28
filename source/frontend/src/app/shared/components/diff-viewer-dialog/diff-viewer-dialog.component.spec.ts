import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { MessageService } from 'primeng/api';
import { of, throwError } from 'rxjs';
import { DiffViewerDialogComponent } from './diff-viewer-dialog.component';
import { CustomFieldService } from '../../../core/services/custom-field.service';
import { PanelService } from '../../../core/services/panel.service';

const VALID_DIFF = `--- a/main.go
+++ b/main.go
@@ -1,3 +1,4 @@
 package main

+import "fmt"
 func main() {}
`;

const VERSION_1 = {
  id: 'v1-id',
  version_number: 1,
  created_by: 'api' as const,
  created_at: '2026-05-27T10:00:00Z',
};
const VERSION_2 = {
  id: 'v2-id',
  version_number: 2,
  created_by: 'user' as const,
  created_at: '2026-05-27T11:00:00Z',
};

describe('DiffViewerDialogComponent', () => {
  let fixture: ComponentFixture<DiffViewerDialogComponent>;
  let component: DiffViewerDialogComponent;
  let cfSvc: jasmine.SpyObj<CustomFieldService>;

  beforeEach(async () => {
    cfSvc = jasmine.createSpyObj('CustomFieldService', [
      'listDiffVersions',
      'getDiffVersion',
      'setValues',
      'restoreDiffVersion',
    ]);
    cfSvc.listDiffVersions.and.returnValue(of([VERSION_1]));
    cfSvc.getDiffVersion.and.returnValue(of({ ...VERSION_1, content: VALID_DIFF }));
    cfSvc.setValues.and.returnValue(of(void 0));
    cfSvc.restoreDiffVersion.and.returnValue(of({ ...VERSION_2, content: VALID_DIFF }));

    await TestBed.configureTestingModule({
      imports: [DiffViewerDialogComponent],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        MessageService,
        { provide: CustomFieldService, useValue: cfSvc },
        PanelService,
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(DiffViewerDialogComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('taskId', 'task-123');
    fixture.componentRef.setInput('fieldId', 'field-456');
    fixture.componentRef.setInput('fieldName', 'PR Diff');
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  });

  it('should create the component', () => {
    expect(component).toBeTruthy();
  });

  it('should load versions on init and render diff HTML', () => {
    expect(cfSvc.listDiffVersions).toHaveBeenCalledWith('task-123', 'field-456');
    expect(cfSvc.getDiffVersion).toHaveBeenCalled();

    const content = fixture.nativeElement.innerHTML as string;
    // diff2html produces a table for unified diffs
    expect(content).toContain('d2h');
  });

  it('should toggle outputFormat signal when format button changes', () => {
    expect(component.outputFormat()).toBe('line-by-line');
    component.outputFormat.set('side-by-side');
    fixture.detectChanges();
    expect(component.outputFormat()).toBe('side-by-side');
  });

  it('should change version and reload content when version selected', () => {
    cfSvc.listDiffVersions.and.returnValue(of([VERSION_1, VERSION_2]));
    cfSvc.getDiffVersion.and.callFake((taskId, fieldId, versionId) => {
      return of({ ...(versionId === 'v2-id' ? VERSION_2 : VERSION_1), content: VALID_DIFF });
    });
    component.ngOnInit();
    fixture.detectChanges();

    component.onVersionChange('v2-id');
    fixture.detectChanges();

    expect(cfSvc.getDiffVersion).toHaveBeenCalledWith('task-123', 'field-456', 'v2-id');
  });

  it('should show validation error on 422 response when saving diff', () => {
    component.editMode.set(true);
    component.editValue.set('invalid diff content');
    fixture.detectChanges();

    const errorResponse = {
      status: 422,
      error: {
        error: {
          code: 'VALIDATION_ERROR',
          details: [{ field_id: 'field-456', message: 'invalid unified diff: ...' }],
        },
      },
    };
    cfSvc.setValues.and.returnValue(throwError(() => errorResponse));

    component.saveDiff();
    fixture.detectChanges();

    expect(component.validationError()).toContain('invalid unified diff');
  });

  it('should call setValues and reload on successful save', () => {
    component.editMode.set(true);
    component.editValue.set(VALID_DIFF);
    fixture.detectChanges();

    cfSvc.setValues.and.returnValue(of(void 0));
    cfSvc.listDiffVersions.and.returnValue(of([VERSION_1]));
    cfSvc.getDiffVersion.and.returnValue(of({ ...VERSION_1, content: VALID_DIFF }));

    component.saveDiff();
    fixture.detectChanges();

    expect(cfSvc.setValues).toHaveBeenCalledWith('task-123', [{ field_id: 'field-456', value: VALID_DIFF }]);
    expect(component.editMode()).toBe(false);
  });
});
