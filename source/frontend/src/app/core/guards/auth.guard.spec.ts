import { TestBed } from '@angular/core/testing';
import { Router, UrlTree } from '@angular/router';
import { provideZonelessChangeDetection, signal } from '@angular/core';

import { authGuard } from './auth.guard';
import { AuthService } from '../services/auth.service';

describe('authGuard', () => {
  let routerSpy: jasmine.SpyObj<Router>;

  beforeEach(() => {
    routerSpy = jasmine.createSpyObj('Router', ['navigate', 'createUrlTree']);
    routerSpy.createUrlTree.and.returnValue({ toString: () => '/login' } as UrlTree);

    TestBed.configureTestingModule({
      providers: [
        provideZonelessChangeDetection(),
        { provide: Router, useValue: routerSpy },
      ],
    });
  });

  it('returns true when AuthService.isLoggedIn() is true', () => {
    const authServiceMock = { isLoggedIn: signal(true) };
    TestBed.overrideProvider(AuthService, { useValue: authServiceMock });

    const result = TestBed.runInInjectionContext(() => authGuard({} as never, {} as never));

    expect(result).toBeTrue();
  });

  it('returns UrlTree pointing to /login when AuthService.isLoggedIn() is false', () => {
    const authServiceMock = { isLoggedIn: signal(false) };
    TestBed.overrideProvider(AuthService, { useValue: authServiceMock });

    const result = TestBed.runInInjectionContext(() => authGuard({} as never, {} as never));

    expect(result).not.toBeTrue();
    expect(routerSpy.createUrlTree).toHaveBeenCalledWith(['/login']);
  });
});
