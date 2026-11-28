import { ComponentFixture, TestBed, fakeAsync, tick } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { provideZonelessChangeDetection } from '@angular/core';
import { provideAnimations } from '@angular/platform-browser/animations';
import { providePrimeNG } from 'primeng/config';
import Aura from '@primeuix/themes/aura';
import { of, throwError } from 'rxjs';
import { Router } from '@angular/router';
import { LoginComponent } from './login.component';
import { AuthService } from '../../core/services/auth.service';

describe('LoginComponent', () => {
  let fixture: ComponentFixture<LoginComponent>;
  let component: LoginComponent;
  let authServiceSpy: jasmine.SpyObj<AuthService>;
  let router: Router;

  beforeEach(async () => {
    authServiceSpy = jasmine.createSpyObj('AuthService', ['login', 'logout', 'getToken'], {
      isLoggedIn: jasmine.createSpy('isLoggedIn').and.returnValue(false),
    });

    await TestBed.configureTestingModule({
      imports: [LoginComponent],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([]),
        provideAnimations(),
        providePrimeNG({ theme: { preset: Aura } }),
        { provide: AuthService, useValue: authServiceSpy },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(LoginComponent);
    component = fixture.componentInstance;
    router = TestBed.inject(Router);
    fixture.detectChanges();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  it('should have an invalid form initially', () => {
    expect(component.form.invalid).toBeTrue();
  });

  it('should not call AuthService.login when form is invalid', () => {
    component.submit();
    expect(authServiceSpy.login).not.toHaveBeenCalled();
  });

  it('should call AuthService.login with form values when form is valid', fakeAsync(() => {
    authServiceSpy.login.and.returnValue(of({ token: 'test-token' }));

    component.form.setValue({ email: 'user@example.com', password: 'secret' });
    component.submit();
    tick();

    expect(authServiceSpy.login).toHaveBeenCalledWith('user@example.com', 'secret');
  }));

  it('should set loading to true during submission', fakeAsync(() => {
    authServiceSpy.login.and.returnValue(of({ token: 'test-token' }));

    component.form.setValue({ email: 'user@example.com', password: 'secret' });
    component.submit();

    expect(component.loading()).toBeTrue();
    tick();
  }));

  it('should set error signal on login failure', fakeAsync(() => {
    authServiceSpy.login.and.returnValue(throwError(() => new Error('Unauthorized')));

    component.form.setValue({ email: 'user@example.com', password: 'wrong' });
    component.submit();
    tick();

    expect(component.error()).toBe('Invalid credentials. Please try again.');
    expect(component.loading()).toBeFalse();
  }));

  it('should navigate to /projects on successful login', fakeAsync(() => {
    authServiceSpy.login.and.returnValue(of({ token: 'test-token' }));
    const navigateSpy = spyOn(router, 'navigate').and.returnValue(Promise.resolve(true));

    component.form.setValue({ email: 'user@example.com', password: 'secret' });
    component.submit();
    tick();

    expect(navigateSpy).toHaveBeenCalledWith(['/projects']);
  }));
});
