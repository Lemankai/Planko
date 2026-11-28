import { TestBed } from '@angular/core/testing';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideZonelessChangeDetection } from '@angular/core';
import { Router } from '@angular/router';

import { AuthService } from './auth.service';

describe('AuthService', () => {
  let service: AuthService;
  let httpTesting: HttpTestingController;
  let routerSpy: jasmine.SpyObj<Router>;

  beforeEach(() => {
    routerSpy = jasmine.createSpyObj('Router', ['navigate', 'createUrlTree']);
    localStorage.removeItem('taskboard_jwt');

    TestBed.configureTestingModule({
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: Router, useValue: routerSpy },
      ],
    });

    service = TestBed.inject(AuthService);
    httpTesting = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpTesting.verify();
    localStorage.removeItem('taskboard_jwt');
  });

  it('getToken() returns null when no token stored', () => {
    expect(service.getToken()).toBeNull();
  });

  it('isLoggedIn() returns false when no token stored', () => {
    expect(service.isLoggedIn()).toBeFalse();
  });

  it('isLoggedIn() returns true when token exists in localStorage', () => {
    localStorage.setItem('taskboard_jwt', 'test-token');
    // Re-create service to pick up localStorage value
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: Router, useValue: routerSpy },
      ],
    });
    const freshService = TestBed.inject(AuthService);
    expect(freshService.isLoggedIn()).toBeTrue();
    expect(freshService.getToken()).toBe('test-token');
    localStorage.removeItem('taskboard_jwt');
  });

  it('login() POSTs to correct URL and stores token on success', () => {
    let completed = false;

    service.login('admin@example.com', 'secret').subscribe(() => {
      completed = true;
    });

    const req = httpTesting.expectOne('/api/v1/auth/login');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ email: 'admin@example.com', password: 'secret' });

    req.flush({ token: 'jwt-token-value' });

    expect(completed).toBeTrue();
    expect(service.getToken()).toBe('jwt-token-value');
    expect(service.isLoggedIn()).toBeTrue();
    expect(localStorage.getItem('taskboard_jwt')).toBe('jwt-token-value');
  });

  it('logout() clears token from signal and localStorage, navigates to /login', () => {
    localStorage.setItem('taskboard_jwt', 'existing-token');
    service['_token'].set('existing-token');

    service.logout();

    expect(service.getToken()).toBeNull();
    expect(service.isLoggedIn()).toBeFalse();
    expect(localStorage.getItem('taskboard_jwt')).toBeNull();
    expect(routerSpy.navigate).toHaveBeenCalledWith(['/login']);
  });
});
