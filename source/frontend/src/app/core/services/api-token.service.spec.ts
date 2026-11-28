import { TestBed } from '@angular/core/testing';
import { HttpClientTestingModule, HttpTestingController } from '@angular/common/http/testing';
import { provideZonelessChangeDetection } from '@angular/core';
import { ApiTokenService } from './api-token.service';
import { environment } from '../../../environments/environment';
import { ApiToken, ApiTokenWithSecret } from '../models/api-token';

describe('ApiTokenService', () => {
  let service: ApiTokenService;
  let httpMock: HttpTestingController;

  const mockToken: ApiToken = {
    id: 'token-uuid-1',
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

  beforeEach(() => {
    TestBed.configureTestingModule({
      imports: [HttpClientTestingModule],
      providers: [provideZonelessChangeDetection()],
    });
    service = TestBed.inject(ApiTokenService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('should be created', () => {
    expect(service).toBeTruthy();
  });

  it('list() should GET /api-tokens and return token array', () => {
    service.list().subscribe(tokens => {
      expect(tokens.length).toBe(1);
      expect(tokens[0].name).toBe('Test Token');
    });

    const req = httpMock.expectOne(`${environment.apiUrl}/api-tokens`);
    expect(req.request.method).toBe('GET');
    req.flush({ data: [mockToken], pagination: { total: 1, limit: 0, offset: 0 } });
  });

  it('listForProject() should GET /projects/:id/api-tokens', () => {
    service.listForProject('project-uuid').subscribe(tokens => {
      expect(tokens).toBeDefined();
    });

    const req = httpMock.expectOne(`${environment.apiUrl}/projects/project-uuid/api-tokens`);
    expect(req.request.method).toBe('GET');
    req.flush({ data: [], pagination: { total: 0, limit: 0, offset: 0 } });
  });

  it('create() should POST /api-tokens and return token with plaintext', () => {
    const withSecret: ApiTokenWithSecret = { ...mockToken, token: 'plk_g_plaintextvalue' };

    service.create({ name: 'My Token', scope: 'global' }).subscribe(result => {
      expect(result.token).toBe('plk_g_plaintextvalue');
    });

    const req = httpMock.expectOne(`${environment.apiUrl}/api-tokens`);
    expect(req.request.method).toBe('POST');
    expect(req.request.body.name).toBe('My Token');
    req.flush(withSecret);
  });

  it('regenerate() should POST /api-tokens/:id/regenerate', () => {
    const withSecret: ApiTokenWithSecret = { ...mockToken, token: 'plk_g_newplaintext' };

    service.regenerate('token-uuid-1').subscribe(result => {
      expect(result.token).toBe('plk_g_newplaintext');
    });

    const req = httpMock.expectOne(`${environment.apiUrl}/api-tokens/token-uuid-1/regenerate`);
    expect(req.request.method).toBe('POST');
    req.flush(withSecret);
  });

  it('delete() should DELETE /api-tokens/:id', () => {
    service.delete('token-uuid-1').subscribe();

    const req = httpMock.expectOne(`${environment.apiUrl}/api-tokens/token-uuid-1`);
    expect(req.request.method).toBe('DELETE');
    req.flush(null);
  });
});
