import { TestBed } from '@angular/core/testing';
import {
  HttpClient,
  provideHttpClient,
  withInterceptors,
} from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { provideZonelessChangeDetection } from '@angular/core';
import { MessageService } from 'primeng/api';
import { AuthService } from '../services/auth.service';
import { errorInterceptor } from './error.interceptor';

describe('errorInterceptor', () => {
  let httpTesting: HttpTestingController;
  let http: HttpClient;
  let messageService: jasmine.SpyObj<MessageService>;
  let authService: jasmine.SpyObj<AuthService>;

  beforeEach(() => {
    messageService = jasmine.createSpyObj('MessageService', ['add']);
    authService = jasmine.createSpyObj('AuthService', ['logout']);

    TestBed.configureTestingModule({
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(withInterceptors([errorInterceptor])),
        provideHttpClientTesting(),
        { provide: MessageService, useValue: messageService },
        { provide: AuthService, useValue: authService },
      ],
    });

    httpTesting = TestBed.inject(HttpTestingController);
    http = TestBed.inject(HttpClient);
  });

  afterEach(() => {
    httpTesting.verify();
  });

  it('Test 1: 500 error triggers messageService.add with backend error message', () => {
    http.get('/api/tasks').subscribe({ error: () => {} });

    const req = httpTesting.expectOne('/api/tasks');
    req.flush(
      { error: { message: 'Internal Server Error' } },
      { status: 500, statusText: 'Internal Server Error' },
    );

    expect(messageService.add).toHaveBeenCalledOnceWith(
      jasmine.objectContaining({
        severity: 'error',
        detail: 'Internal Server Error',
        life: 5000,
      }),
    );
  });

  it('Test 2: 401 on non-login URL calls authService.logout and does NOT toast', () => {
    http.get('/api/tasks').subscribe({ error: () => {} });

    const req = httpTesting.expectOne('/api/tasks');
    req.flush(null, { status: 401, statusText: 'Unauthorized' });

    expect(authService.logout).toHaveBeenCalled();
    expect(messageService.add).not.toHaveBeenCalled();
  });

  it('Test 3: 401 on /auth/login does NOT call authService.logout and does NOT toast', () => {
    http.post('/api/v1/auth/login', {}).subscribe({ error: () => {} });

    const req = httpTesting.expectOne('/api/v1/auth/login');
    req.flush(null, { status: 401, statusText: 'Unauthorized' });

    expect(authService.logout).not.toHaveBeenCalled();
    expect(messageService.add).not.toHaveBeenCalled();
  });

  it('Test 4: 404 error does NOT call messageService.add', () => {
    http.get('/api/tasks/not-found').subscribe({ error: () => {} });

    const req = httpTesting.expectOne('/api/tasks/not-found');
    req.flush(null, { status: 404, statusText: 'Not Found' });

    expect(messageService.add).not.toHaveBeenCalled();
  });

  it('Test 5: Network error (status 0) triggers toast with Connection lost detail', () => {
    http.get('/api/tasks').subscribe({ error: () => {} });

    const req = httpTesting.expectOne('/api/tasks');
    req.error(new ProgressEvent('error'), { status: 0, statusText: 'Unknown Error' });

    expect(messageService.add).toHaveBeenCalledOnceWith(
      jasmine.objectContaining({
        severity: 'error',
        detail: 'Connection lost — check your network',
        life: 5000,
      }),
    );
  });

  it('Test 6: Backend error with {error: {message: "Task not found"}} extracts message', () => {
    http.get('/api/tasks/123').subscribe({ error: () => {} });

    const req = httpTesting.expectOne('/api/tasks/123');
    req.flush(
      { error: { message: 'Task not found' } },
      { status: 422, statusText: 'Unprocessable Entity' },
    );

    expect(messageService.add).toHaveBeenCalledOnceWith(
      jasmine.objectContaining({
        severity: 'error',
        detail: 'Task not found',
        life: 5000,
      }),
    );
  });

  it('Test 7: Backend error with unexpected body format falls back to "Something went wrong"', () => {
    http.get('/api/tasks').subscribe({ error: () => {} });

    const req = httpTesting.expectOne('/api/tasks');
    req.flush('unexpected string body', { status: 503, statusText: 'Service Unavailable' });

    expect(messageService.add).toHaveBeenCalledOnceWith(
      jasmine.objectContaining({
        severity: 'error',
        detail: 'Something went wrong',
        life: 5000,
      }),
    );
  });
});
