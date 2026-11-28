import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  DestroyRef,
  ElementRef,
  ViewEncapsulation,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { ButtonModule } from 'primeng/button';
import { PanelSize } from '../../../core/services/panel.service';

@Component({
  selector: 'app-slide-panel',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  encapsulation: ViewEncapsulation.None,
  imports: [ButtonModule],
  template: `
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
        <ng-content select="[panel-icon]" />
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
      if (preset) {
        this.sizeChange.emit(preset);
      }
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
      if (active && active.closest('.p-overlay-mask, .p-select-overlay, .p-autocomplete-overlay, .p-popover')) {
        return;
      }

      const focusableNow = panelNative.querySelectorAll<HTMLElement>(
        'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])'
      );
      if (!focusableNow.length) return;

      const first = focusableNow[0];
      const last = focusableNow[focusableNow.length - 1];

      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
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
