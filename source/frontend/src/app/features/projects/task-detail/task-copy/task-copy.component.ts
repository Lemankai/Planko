import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
  viewChild,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ButtonModule } from 'primeng/button';
import { PopoverModule } from 'primeng/popover';
import { Popover } from 'primeng/popover';
import { CheckboxModule } from 'primeng/checkbox';
import { MessageService } from 'primeng/api';
import { TaskDetail } from '../../../../core/models/task.model';
import { CustomFieldDefinition } from '../../../../core/models/custom-field.model';
import { CopyFormat, formatTask } from './task-copy.formatter';

/** Pole dostępne do zaznaczenia w popoverze kopiowania */
interface CopyableField {
  key: string;       // 'description' | def.id
  label: string;     // 'Opis' | def.name
  kind: 'description' | 'custom';
}

@Component({
  selector: 'app-task-copy',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ButtonModule, PopoverModule, CheckboxModule, FormsModule],
  templateUrl: './task-copy.component.html',
})
export class TaskCopyComponent {
  // Wejścia komponentu
  readonly task = input.required<TaskDetail>();
  readonly definitions = input<CustomFieldDefinition[]>([]);  // posortowana lista z rodzica
  readonly prefix = input<string>('');

  // Lokalny stan
  private readonly messageService = inject(MessageService);
  private readonly popover = viewChild.required<Popover>('popover');
  readonly selectedFieldKeys = signal<Set<string>>(new Set());

  // Obliczona lista pól do skopiowania: opis + non-diff custom fields z definicją
  readonly copyableFields = computed<CopyableField[]>(() => {
    const t = this.task();
    const defs = this.definitions().slice().sort((a, b) => a.sort_order - b.sort_order);
    const fields: CopyableField[] = [];

    if (t.description && t.description.trim().length > 0) {
      fields.push({ key: 'description', label: 'Opis', kind: 'description' });
    }

    for (const d of defs) {
      // Pole diff nigdy nie pojawia się w popoverze
      if (d.field_type === 'diff') continue;
      fields.push({ key: d.id, label: d.name, kind: 'custom' });
    }

    return fields;
  });

  constructor() {
    // Przy każdej zmianie tasku lub listy pól — resetuj zaznaczenie zgodnie z copy_checked_by_default
    effect(() => {
      const fields = this.copyableFields();
      const defs = this.definitions();
      const defaultChecked = new Set<string>();
      for (const f of fields) {
        if (f.kind === 'description') {
          defaultChecked.add(f.key);
          continue;
        }
        const def = defs.find(d => d.id === f.key);
        // Backward-compat: nieznana definicja = true; jawnie false → odznaczone
        if (!def || def.copy_checked_by_default !== false) {
          defaultChecked.add(f.key);
        }
      }
      this.selectedFieldKeys.set(defaultChecked);
    });
  }

  /** Sprawdza czy dane pole jest zaznaczone */
  isChecked(key: string): boolean {
    return this.selectedFieldKeys().has(key);
  }

  /** Przełącza zaznaczenie pola */
  toggle(key: string): void {
    this.selectedFieldKeys.update(curr => {
      const next = new Set(curr);
      if (next.has(key)) {
        next.delete(key);
      } else {
        next.add(key);
      }
      return next;
    });
  }

  /** Otwiera/zamyka popover */
  openPopover(event: Event): void {
    this.popover().toggle(event);
  }

  /** Kopiuje zaznaczone pola do schowka w wybranym formacie */
  async copy(format: CopyFormat): Promise<void> {
    const selected = this.selectedFieldKeys();
    const includeDescription = selected.has('description');
    const includedFieldIds = new Set<string>(
      [...selected].filter(k => k !== 'description')
    );

    const output = formatTask({
      task: this.task(),
      definitions: this.definitions(),
      prefix: this.prefix(),
      includeDescription,
      includedFieldIds,
      format,
    });

    try {
      await navigator.clipboard.writeText(output);
      this.messageService.add({
        severity: 'success',
        summary: 'Skopiowano',
        detail: format === 'textile' ? 'Skopiowano jako Textile' : 'Skopiowano jako Markdown',
      });
      this.popover().hide();
    } catch {
      this.messageService.add({
        severity: 'error',
        summary: 'Błąd kopiowania',
        detail: 'Nie udało się skopiować do schowka',
      });
    }
  }
}
