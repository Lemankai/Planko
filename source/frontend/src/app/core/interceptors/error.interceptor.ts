import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { catchError, throwError } from 'rxjs';
import { MessageService } from 'primeng/api';
import { AuthService } from '../services/auth.service';

export const errorInterceptor: HttpInterceptorFn = (req, next) => {
  const messageService = inject(MessageService);
  const authService = inject(AuthService);

  return next(req).pipe(
    catchError((error: HttpErrorResponse) => {
      if (error.status === 401) {
        if (!req.url.includes('/auth/login')) {
          authService.logout();
        }
        return throwError(() => error);
      }

      if (error.status === 404) {
        return throwError(() => error);
      }

      if (error.status === 0) {
        messageService.add({
          severity: 'error',
          summary: 'Error',
          detail: 'Connection lost — check your network',
          life: 5000,
        });
        return throwError(() => error);
      }

      const detail = error.error?.error?.message ?? 'Something went wrong';
      messageService.add({
        severity: 'error',
        summary: 'Error',
        detail,
        life: 5000,
      });
      return throwError(() => error);
    }),
  );
};
