import { computed, Injectable, signal } from '@angular/core';

export type PanelSlot = 'right' | 'left' | 'center';
export type PanelSize = 'sm' | 'md' | 'lg' | 'xl';

export interface PanelState {
  isOpen: boolean;
  title: string;
  size: PanelSize;
}

@Injectable({ providedIn: 'root' })
export class PanelService {
  private readonly _right = signal<PanelState>({ isOpen: false, title: '', size: 'md' });
  private readonly _left = signal<PanelState>({ isOpen: false, title: '', size: 'md' });
  private readonly _center = signal<PanelState>({ isOpen: false, title: '', size: 'md' });

  readonly right = this._right.asReadonly();
  readonly left = this._left.asReadonly();
  readonly center = this._center.asReadonly();

  readonly anyOpen = computed(() =>
    this._right().isOpen || this._left().isOpen || this._center().isOpen
  );

  openRight(title: string, size: PanelSize = 'md'): void {
    this._right.set({ isOpen: true, title, size });
  }

  openLeft(title: string, size: PanelSize = 'md'): void {
    this._left.set({ isOpen: true, title, size });
  }

  openCenter(title: string, size: PanelSize = 'md'): void {
    this._center.set({ isOpen: true, title, size });
  }

  openNext(title: string, size: PanelSize = 'md'): PanelSlot {
    if (!this._right().isOpen) { this.openRight(title, size); return 'right'; }
    if (!this._left().isOpen) { this.openLeft(title, size); return 'left'; }
    this.openCenter(title, size);
    return 'center';
  }

  close(slot: PanelSlot): void {
    if (slot === 'right') {
      this.closeAll();
    } else if (slot === 'left') {
      this._left.update(s => ({ ...s, isOpen: false }));
      this._center.update(s => ({ ...s, isOpen: false }));
    } else {
      this._center.update(s => ({ ...s, isOpen: false }));
    }
  }

  closeAll(): void {
    this._right.update(s => ({ ...s, isOpen: false }));
    this._left.update(s => ({ ...s, isOpen: false }));
    this._center.update(s => ({ ...s, isOpen: false }));
  }
}
