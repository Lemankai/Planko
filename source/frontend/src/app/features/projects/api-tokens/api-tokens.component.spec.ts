import { TestBed } from '@angular/core/testing';
import { ComponentFixture } from '@angular/core/testing';
import { provideZonelessChangeDetection } from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import { of } from 'rxjs';
import { ApiTokensComponent } from './api-tokens.component';
import { ApiTokenService } from '../../../core/services/api-token.service';
import { ProjectService } from '../../../core/services/project.service';
import { ApiToken } from '../../../core/models/api-token';
import { MessageService } from 'primeng/api';

describe('ApiTokensComponent', () => {
  let component: ApiTokensComponent;
  let fixture: ComponentFixture<ApiTokensComponent>;

  const mockToken: ApiToken = {
    id: 'token-1',
    name: 'Test Token',
    token_prefix: 'plk_g_ab',
    scope: 'global',
    project_id: null,
    is_active: true,
    expires_at: null,
    last_used_at: null,
    created_at: '2026-05-28T00:00:00Z',
    created_by: 'user',
  };

  const apiTokenServiceMock = {
    list: () => of([mockToken]),
    listForProject: (_id: string) => of([mockToken]),
    create: (_req: unknown) => of({ ...mockToken, token: 'plk_g_plaintextvalue' }),
    regenerate: (_id: string) => of({ ...mockToken, token: 'plk_g_newtoken' }),
    delete: (_id: string) => of(undefined),
  };

  const projectServiceMock = {
    list: () => of([]),
    getById: (_id: string) => of({ id: 'project-uuid', name: 'Test Project', slug: 'test-project', status: 'active' }),
  };

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ApiTokensComponent],
      providers: [
        provideZonelessChangeDetection(),
        { provide: ApiTokenService, useValue: apiTokenServiceMock },
        { provide: ProjectService, useValue: projectServiceMock },
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: { paramMap: { get: () => null } },
            paramMap: of(new Map()),
          },
        },
        MessageService,
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(ApiTokensComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  it('should load tokens on init in global view', () => {
    expect(component.isGlobalView()).toBe(true);
    expect(component.tokens().length).toBe(1);
    expect(component.tokens()[0].name).toBe('Test Token');
  });

  it('should open create form dialog', () => {
    expect(component.createDialogVisible).toBe(false);
    component.openCreateForm();
    expect(component.createDialogVisible).toBe(true);
  });

  it('should show new token modal after create', () => {
    component.openCreateForm();
    component.createForm.setValue({ name: 'My Token', scope: 'global', project_id: null, expires_at: null });
    component.submitCreate();

    expect(component.newTokenDialogVisible).toBe(true);
    expect(component.newTokenPlaintext()).toBe('plk_g_plaintextvalue');
  });

  it('should close new token dialog and clear plaintext', () => {
    component.newTokenPlaintext.set('plk_g_sometoken');
    component.newTokenDialogVisible = true;
    component.closeNewTokenDialog();

    expect(component.newTokenDialogVisible).toBe(false);
    expect(component.newTokenPlaintext()).toBe('');
  });

  it('isExpired() should return false for tokens without expires_at', () => {
    expect(component.isExpired(mockToken)).toBe(false);
  });

  it('isExpired() should return true for expired tokens', () => {
    const expired: ApiToken = { ...mockToken, expires_at: '2020-01-01T00:00:00Z' };
    expect(component.isExpired(expired)).toBe(true);
  });

  it('isExpired() should return false for future expiry', () => {
    const future: ApiToken = { ...mockToken, expires_at: '2099-01-01T00:00:00Z' };
    expect(component.isExpired(future)).toBe(false);
  });

  it('buildSetupCommand uses real project slug for project tokens', () => {
    component.projectSlug.set('test-project');
    const cmd = (component as unknown as { buildSetupCommand(t: string): string })
      .buildSetupCommand('plk_p_sometoken123');
    expect(cmd).toContain('PROJECT_SLUG=test-project');
    expect(cmd).not.toContain('<project_slug>');
  });

  it('buildSetupCommand leaves global token command without PROJECT_SLUG', () => {
    const cmd = (component as unknown as { buildSetupCommand(t: string): string })
      .buildSetupCommand('plk_g_sometoken123');
    expect(cmd).not.toContain('PROJECT_SLUG=');
    expect(cmd).toContain('~/.planko/config');
  });

  it('buildSetupCommand uses _planko_set upsert for project token (no cat > overwrite)', () => {
    component.projectSlug.set('test-project');
    const cmd = (component as unknown as { buildSetupCommand(t: string): string })
      .buildSetupCommand('plk_p_sometoken123');
    expect(cmd).toContain('_planko_set');
    expect(cmd).toContain('PLANKO_API_KEY');
    expect(cmd).not.toContain('cat > ');
  });

  it('buildSetupCommand uses _planko_set upsert for global token (no cat > overwrite)', () => {
    const cmd = (component as unknown as { buildSetupCommand(t: string): string })
      .buildSetupCommand('plk_g_sometoken123');
    expect(cmd).toContain('_planko_set');
    expect(cmd).not.toContain('cat > ');
  });
});
