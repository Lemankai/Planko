import { Injectable, signal } from '@angular/core';

@Injectable({ providedIn: 'root' })
export class LayoutService {
  private readonly _sidebarVisible = signal(true);
  readonly sidebarVisible = this._sidebarVisible.asReadonly();

  setSidebarVisible(visible: boolean): void {
    this._sidebarVisible.set(visible);
  }
}
