# Slide Panel — pełny kontekst komponentu

## Technologia
- Angular 20, standalone components, Signals, OnPush
- PrimeNG 20 (UI components)
- CSS custom properties: `--p-surface-card`, `--p-surface-ground`, `--p-surface-border`, `--p-primary-color`, `--p-text-color`, `--p-text-muted-color` — definiowane przez PrimeNG theme (Aura preset)
- Font: Inter (300–700)

---

## slide-panel.component.ts

```typescript
import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  DestroyRef,
  ElementRef,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { animate, style, transition, trigger } from '@angular/animations';
import { ButtonModule } from 'primeng/button';
import { PanelSize } from '../../../core/services/panel.service';

@Component({
  selector: 'app-slide-panel',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ButtonModule],
  animations: [
    trigger('fadeBackdrop', [
      transition(':enter', [style({ opacity: 0 }), animate('200ms ease-out', style({ opacity: 1 }))]),
      transition(':leave', [animate('180ms ease-in', style({ opacity: 0 }))]),
    ]),
  ],
  template: `
    @if (isOpen()) {
      <div class="panel-backdrop" (click)="closed.emit()" [@fadeBackdrop]></div>
    }
    <div #panelEl
         class="slide-panel"
         [class.panel-open]="isOpen()"
         [class.panel-right]="side() === 'right'"
         [class.panel-left]="side() === 'left'"
         [style.width.px]="isMobile() ? null : currentWidth()"
         role="dialog"
         [attr.aria-modal]="isOpen()"
         [attr.aria-label]="title()">
      @if (!isMobile() && resizable()) {
        <div class="drag-handle" (mousedown)="onDragStart($event)"></div>
      }
      <div class="panel-header">
        <span class="panel-title">{{ title() }}</span>
        <div class="panel-header-actions">
          @if (!isMobile()) {
            <div class="size-presets">
              @for (preset of presets; track preset.key) {
                <button class="preset-btn"
                        [class.preset-active]="activePreset() === preset.key"
                        (click)="setPreset(preset.key)"
                        type="button">{{ preset.label }}</button>
              }
            </div>
          }
          <button class="close-btn" (click)="closed.emit()" type="button" aria-label="Close panel">
            <i class="pi pi-times"></i>
          </button>
        </div>
      </div>
      <div class="panel-body">
        <ng-content />
      </div>
      <div class="panel-footer">
        <ng-content select="[panel-footer]" />
      </div>
    </div>
  `,
  styleUrl: './slide-panel.component.scss',
})
export class SlidePanelComponent {
  readonly side = input<'left' | 'right'>('right');
  readonly isOpen = input<boolean>(false);
  readonly title = input<string>('');
  readonly size = input<PanelSize>('md');
  readonly resizable = input<boolean>(true);

  readonly closed = output<void>();
  readonly sizeChange = output<PanelSize>();

  readonly currentWidth = signal(550);
  readonly isMobile = signal(false);

  private readonly cdr = inject(ChangeDetectorRef);
  private readonly destroyRef = inject(DestroyRef);
  readonly panelEl = viewChild<ElementRef>('panelEl');

  readonly SIZE_WIDTHS: Record<PanelSize, number> = { sm: 400, md: 550, lg: 750, xl: 950 };
  readonly MIN_WIDTH = 350;
  readonly SNAP_THRESHOLD = 15;

  readonly presets: { key: PanelSize; label: string }[] = [
    { key: 'sm', label: 'S' },
    { key: 'md', label: 'M' },
    { key: 'lg', label: 'L' },
  ];

  readonly activePreset = computed(() => {
    const w = this.currentWidth();
    for (const [key, val] of Object.entries(this.SIZE_WIDTHS) as [PanelSize, number][]) {
      if (w === val) return key;
    }
    return null;
  });

  private focusTrapKeydownListener: ((e: KeyboardEvent) => void) | null = null;

  constructor() {
    if (typeof window !== 'undefined') {
      const checkMobile = () => window.innerWidth > 0 && window.innerWidth < 768;
      this.isMobile.set(checkMobile());
      const onResize = () => {
        this.isMobile.set(checkMobile());
        this.cdr.markForCheck();
      };
      window.addEventListener('resize', onResize);
      this.destroyRef.onDestroy(() => window.removeEventListener('resize', onResize));
    }

    effect(() => {
      const s = this.size();
      this.currentWidth.set(this.SIZE_WIDTHS[s]);
    });

    effect(() => {
      const open = this.isOpen();
      if (open) {
        setTimeout(() => this.trapFocus(), 50);
      } else {
        this.removeFocusTrap();
      }
    });
  }

  onDragStart(event: MouseEvent): void {
    if (!this.resizable() || this.isMobile()) return;
    event.preventDefault();
    const startX = event.clientX;
    const startWidth = this.currentWidth();

    const onMouseMove = (e: MouseEvent) => {
      const delta = this.side() === 'right' ? startX - e.clientX : e.clientX - startX;
      const newWidth = Math.min(
        Math.max(startWidth + delta, this.MIN_WIDTH),
        window.innerWidth * 0.85
      );
      this.currentWidth.set(this.snapToPreset(newWidth));
      this.cdr.markForCheck();
    };

    const onMouseUp = () => {
      document.removeEventListener('mousemove', onMouseMove);
      document.removeEventListener('mouseup', onMouseUp);
      document.body.style.userSelect = '';
      const preset = this.activePreset();
      if (preset) this.sizeChange.emit(preset);
    };

    document.body.style.userSelect = 'none';
    document.addEventListener('mousemove', onMouseMove);
    document.addEventListener('mouseup', onMouseUp);
  }

  snapToPreset(width: number): number {
    for (const w of Object.values(this.SIZE_WIDTHS)) {
      if (Math.abs(width - w) <= this.SNAP_THRESHOLD) return w;
    }
    return width;
  }

  setPreset(preset: PanelSize): void {
    this.currentWidth.set(this.SIZE_WIDTHS[preset]);
    this.sizeChange.emit(preset);
  }

  private trapFocus(): void {
    const panelNative = this.panelEl()?.nativeElement as HTMLElement | undefined;
    if (!panelNative) return;
    const focusable = panelNative.querySelectorAll<HTMLElement>(
      'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])'
    );
    if (focusable.length) focusable[0].focus();
    this.removeFocusTrap();
    const keydownHandler = (e: KeyboardEvent) => {
      if (e.key !== 'Tab') return;
      const active = document.activeElement;
      if (active && active.closest('.p-overlay-mask, .p-select-overlay, .p-autocomplete-overlay, .p-popover')) return;
      const focusableNow = panelNative.querySelectorAll<HTMLElement>(
        'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])'
      );
      if (!focusableNow.length) return;
      const first = focusableNow[0];
      const last = focusableNow[focusableNow.length - 1];
      if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
    };
    this.focusTrapKeydownListener = keydownHandler;
    panelNative.addEventListener('keydown', keydownHandler);
  }

  private removeFocusTrap(): void {
    const panelNative = this.panelEl()?.nativeElement as HTMLElement | undefined;
    if (panelNative && this.focusTrapKeydownListener) {
      panelNative.removeEventListener('keydown', this.focusTrapKeydownListener);
      this.focusTrapKeydownListener = null;
    }
  }
}
```

---

## slide-panel.component.scss

```scss
.panel-backdrop {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background: rgba(0, 0, 0, 0.32);
  z-index: 1099;
}

.slide-panel {
  position: fixed;
  top: 0;
  bottom: 0;
  right: 0;
  background: var(--p-surface-card, #ffffff);
  isolation: isolate;
  border-left: 1px solid var(--p-surface-border);
  border-radius: 12px 0 0 12px;
  display: flex;
  flex-direction: column;
  max-width: 85vw;
  transform: translateX(100%);
  transition: transform 220ms ease-out, width 200ms ease;
  box-shadow: -4px 0 12px rgba(0, 0, 0, 0.08), -16px 0 48px rgba(0, 0, 0, 0.12);
  overflow: hidden;
  z-index: 1100;

  &.panel-open {
    transform: translateX(0);
  }

  &.panel-left {
    right: auto;
    left: 0;
    border-left: none;
    border-right: 1px solid var(--p-surface-border);
    border-radius: 0 12px 12px 0;
    transform: translateX(-100%);
    box-shadow: 4px 0 12px rgba(0, 0, 0, 0.08), 16px 0 48px rgba(0, 0, 0, 0.12);
    z-index: 1101;

    &.panel-open {
      transform: translateX(0);
    }

    .drag-handle {
      left: auto;
      right: 0;
      cursor: ew-resize;
    }
  }
}

.drag-handle {
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  width: 6px;
  cursor: ew-resize;
  z-index: 1;
  transition: background 0.15s ease;

  &::before {
    content: '';
    position: absolute;
    top: 0;
    bottom: 0;
    left: -4px;
    width: 14px;
  }

  &::after {
    content: '';
    position: absolute;
    top: 50%;
    left: 50%;
    transform: translate(-50%, -50%);
    width: 2px;
    height: 24px;
    border-radius: 1px;
    background: var(--p-surface-400, #9ca3af);
    opacity: 0;
    transition: opacity 0.2s ease;
  }

  &:hover {
    background: rgba(59, 130, 246, 0.08);

    &::after {
      opacity: 0.7;
    }
  }
}

.panel-left .drag-handle::before {
  left: auto;
  right: -4px;
}

.panel-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 1rem 1.25rem;
  border-bottom: 1px solid var(--p-surface-border);
  flex-shrink: 0;
}

.panel-title {
  font-size: 1rem;
  font-weight: 600;
  color: var(--p-text-color);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex: 1;
  min-width: 0;
}

.panel-header-actions {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-shrink: 0;
}

.size-presets {
  display: flex;
  border: 1px solid var(--p-surface-border);
  border-radius: 6px;
  overflow: hidden;
}

.preset-btn {
  padding: 0.25rem 0.5rem;
  border: none;
  background: transparent;
  color: var(--p-text-muted-color);
  font-size: 0.75rem;
  font-weight: 600;
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease;

  &:hover {
    background: var(--p-surface-100);
  }

  &.preset-active {
    background: var(--p-primary-color);
    color: var(--p-primary-contrast-color);
  }

  & + .preset-btn {
    border-left: 1px solid var(--p-surface-border);
  }
}

.close-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  border: none;
  background: transparent;
  color: var(--p-text-muted-color);
  border-radius: 6px;
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease;

  &:hover {
    background: var(--p-surface-100);
    color: var(--p-text-color);
  }
}

.panel-body {
  flex: 1;
  overflow-y: auto;
  padding: 1.25rem;
}

.panel-footer {
  flex-shrink: 0;
  border-top: 1px solid var(--p-surface-border);

  &:empty {
    display: none;
  }
}

@media (max-width: 767px) {
  .slide-panel {
    width: 100% !important;
    max-width: 100%;
  }
}
```

---

## panel.service.ts

```typescript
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
```

---

## app-shell.component.html (fragment z panelami)

```html
<div class="app-shell" [class.sidebar-collapsed]="sidebarCollapsed()" [class.sidebar-mobile-open]="sidebarMobileOpen()">
  <aside class="sidebar">
    <!-- sidebar nav... -->
  </aside>
  <div class="main-content">
    <header class="topbar">
      <span class="topbar-title">Planko</span>
      <p-button label="Logout" [text]="true" icon="pi pi-sign-out" (onClick)="auth.logout()" />
    </header>
    <main class="content">
      <router-outlet />
    </main>
  </div>
</div>

<!-- Backdrop renderowany przez app-shell gdy jakikolwiek panel otwarty -->
@if (panelService.anyOpen()) {
  <div class="panel-backdrop-overlay" (click)="panelService.closeAll()"></div>
}
```

## app-shell.component.scss (fragment dotyczący paneli)

```scss
.panel-backdrop-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.4);
  z-index: 999;
  animation: panelBackdropFadeIn 200ms ease-out;
}

@keyframes panelBackdropFadeIn {
  from { opacity: 0; }
  to { opacity: 1; }
}
```

## app-shell.component.ts (fragment — scroll lock effect)

```typescript
constructor() {
  effect(() => {
    if (this.panelService.anyOpen()) {
      const scrollbarWidth = window.innerWidth - document.documentElement.clientWidth;
      document.body.style.overflow = 'hidden';
      document.body.style.paddingRight = `${scrollbarWidth}px`;
    } else {
      document.body.style.overflow = '';
      document.body.style.paddingRight = '';
    }
  });
}
```

---

## Znane problemy (do rozwiązania)

1. **Podwójny backdrop** — `app-shell` renderuje `panel-backdrop-overlay` (z-index 999), a `slide-panel.component` renderuje własny `panel-backdrop` (z-index 1099). Oba są aktywne jednocześnie.

2. **Brak tła panelu** — mimo `background: var(--p-surface-card, #ffffff)` w niektórych kontekstach panel jest przezroczysty (problem z PrimeNG CSS layers i `@layer` precedence).

3. **Layout shift** — kompensacja scrollbara przez `paddingRight` na body działa, ale topbar i sidebar mogą nadal drżeć.

4. **Drag handle** — 6px szerokości to za mało. Pseudoelement `::before` rozszerza obszar klikalny do 14px, ale nadal trudny do trafienia.

---

## Użycie (przykład z project-dashboard)

```html
<app-slide-panel side="right" [isOpen]="addTaskVisible()" title="Add Task" size="sm" (closed)="closeAddTask()">
  <!-- treść panelu -->
</app-slide-panel>

<app-slide-panel side="right" [isOpen]="manageLabelsVisible()" title="Manage Labels" size="lg" (closed)="closeManageLabels()">
  <!-- treść panelu -->
</app-slide-panel>
```

Rozmiary: `sm=400px`, `md=550px`, `lg=750px`, `xl=950px`. Min=350px, max=85vw.
