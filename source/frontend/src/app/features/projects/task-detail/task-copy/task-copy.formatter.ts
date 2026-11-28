// Konwersja best-effort; do weryfikacji manualnej w razie złożonego formatowania

import { TaskDetail } from '../../../../core/models/task.model';
import { CustomFieldDefinition, CustomFieldValue } from '../../../../core/models/custom-field.model';

export type CopyFormat = 'textile' | 'markdown';

export interface FormatInput {
  task: Pick<TaskDetail, 'task_number' | 'title' | 'description' | 'custom_fields'>;
  definitions: CustomFieldDefinition[];
  prefix: string;
  includeDescription: boolean;
  includedFieldIds: ReadonlySet<string>;
  format: CopyFormat;
}

/** Główna funkcja formatująca task do Markdown lub Textile */
export function formatTask(input: FormatInput): string {
  const { task, definitions, prefix, includeDescription, includedFieldIds, format } = input;

  const sections: string[] = [];

  // Nagłówek główny
  const header = format === 'markdown'
    ? `# ${prefix}-${task.task_number} ${task.title}`
    : `h1. ${prefix}-${task.task_number} ${task.title}`;
  sections.push(header);

  // Sekcja opisu
  if (includeDescription && task.description && task.description.trim().length > 0) {
    const sectionHeader = format === 'markdown' ? '## Opis' : 'h2. Opis';
    const body = format === 'markdown' ? task.description : markdownToTextile(task.description);
    sections.push(`${sectionHeader}\n\n${body}`);
  }

  // Pola custom fields — iteracja w podanej kolejności (caller pre-sortuje po sort_order)
  const sortedDefs = definitions.slice().sort((a, b) => a.sort_order - b.sort_order);

  for (const def of sortedDefs) {
    // Pole diff nigdy nie pojawia się w skopiowanej treści
    if (def.field_type === 'diff') continue;
    // Pomijamy pola nie zaznaczone przez użytkownika
    if (!includedFieldIds.has(def.id)) continue;

    const cfValue = task.custom_fields.find(v => v.field_id === def.id) ?? null;
    const sectionHeader = format === 'markdown' ? `## ${def.name}` : `h2. ${def.name}`;
    const body = renderFieldValue(def, cfValue, format);
    sections.push(`${sectionHeader}\n\n${body}`);
  }

  // Łączymy sekcje z podwójnym nową linią i dodajemy końcową \n
  return sections.join('\n\n') + '\n';
}

/** Renderuje wartość pola custom field do wybranego formatu */
function renderFieldValue(
  def: CustomFieldDefinition,
  cfValue: CustomFieldValue | null,
  format: CopyFormat
): string {
  const raw = cfValue?.value ?? '';

  switch (def.field_type) {
    case 'text':
    case 'number':
    case 'select': {
      if (!raw) return '_(puste)_';
      return raw;
    }
    case 'markdown': {
      if (!raw || !raw.trim()) return '_(puste)_';
      return format === 'markdown' ? raw : markdownToTextile(raw);
    }
    case 'range': {
      try {
        const parsed = raw ? JSON.parse(raw) : {};
        const min = parsed.min ?? null;
        const max = parsed.max ?? null;
        if (min === null && max === null) return '_(puste)_';
        return `${min !== null ? min : '?'} - ${max !== null ? max : '?'}`;
      } catch {
        return '_(puste)_';
      }
    }
    case 'multi_select': {
      try {
        const arr: string[] = raw ? JSON.parse(raw) : [];
        if (!Array.isArray(arr) || arr.length === 0) return '_(puste)_';
        const bullet = format === 'markdown' ? '-' : '*';
        return arr.map(item => `${bullet} ${item}`).join('\n');
      } catch {
        return '_(puste)_';
      }
    }
    default:
      return raw || '_(puste)_';
  }
}

/**
 * Konwertuje Markdown do Textile (konwersja best-effort).
 *
 * Kolejność przetwarzania jest istotna:
 *  1. Ekstrakcja bloków kodu (fence i inline) → placeholdery
 *  2. Nagłówki (od najdłuższego: #### → h4., ... → h1.)
 *  3. Bold (** → *) PRZED italic
 *  4. Italic (pojedyncze * → _)
 *  5. Linki
 *  6. Listy nieuporządkowane i uporządkowane
 *  7. Cytaty
 *  8. Przywrócenie placeholderów
 *
 * Tabele markdown pozostawione bez zmian — Redmine z markdown_extra obsłuży je;
 * w Textile może nie działać.
 */
export function markdownToTextile(md: string): string {
  let result = md;

  // --- Krok a: ekstrakcja fenced code blocks ---
  const fencedBlocks: Array<{ lang: string; body: string }> = [];
  result = result.replace(/```([a-zA-Z0-9_-]*)\n([\s\S]*?)```/g, (_match, lang: string, body: string) => {
    const idx = fencedBlocks.length;
    fencedBlocks.push({ lang, body });
    return ` FENCE_${idx} `;
  });

  // --- Krok b: ekstrakcja inline code ---
  const inlineCodes: string[] = [];
  result = result.replace(/`([^`\n]+)`/g, (_match, code: string) => {
    const idx = inlineCodes.length;
    inlineCodes.push(code);
    return ` INLINE_${idx} `;
  });

  // --- Krok c: konwersje (kolejność ważna!) ---

  // Nagłówki: od najdłuższego markera, żeby h4 nie został zjedzony przez h1
  result = result.replace(/^#### (.+)$/gm, 'h4. $1');
  result = result.replace(/^### (.+)$/gm, 'h3. $1');
  result = result.replace(/^## (.+)$/gm, 'h2. $1');
  result = result.replace(/^# (.+)$/gm, 'h1. $1');

  // Bold: **text** → *text* (PRZED italic)
  // Używamy placeholderów, żeby wynik *text* nie był ponownie przetworzony przez regex italic
  const boldContents: string[] = [];
  result = result.replace(/\*\*(.+?)\*\*/g, (_m, inner: string) => {
    const idx = boldContents.length;
    boldContents.push(inner);
    return `BBOLD${idx}EBOLD`;
  });

  // Italic: pojedyncze * (nie sąsiadujące z innym *) → _
  result = result.replace(/(?<![\*_])\*([^\s*][^\*]*?)\*(?![\*_])/g, '_$1_');

  // Przywrócenie bold
  boldContents.forEach((inner, idx) => {
    result = result.replace(`BBOLD${idx}EBOLD`, `*${inner}*`);
  });

  // Linki: [label](url) → "label":url
  result = result.replace(/\[([^\]]+)\]\(([^)]+)\)/g, '"$1":$2');

  // Listy nieuporządkowane: - item lub * item → * item
  result = result.replace(/^[-*] (.+)$/gm, '* $1');

  // Listy uporządkowane: 1. item → # item
  result = result.replace(/^\d+\. (.+)$/gm, '# $1');

  // Cytaty: > text → bq. text
  result = result.replace(/^> (.+)$/gm, 'bq. $1');

  // --- Krok d: przywrócenie placeholderów ---

  // Fenced code blocks → <pre><code class="lang">body</code></pre>
  fencedBlocks.forEach(({ lang, body }, idx) => {
    const langAttr = lang ? ` class="${lang}"` : '';
    result = result.replace(` FENCE_${idx} `, `<pre><code${langAttr}>${body}</code></pre>`);
  });

  // Inline code → @code@
  inlineCodes.forEach((code, idx) => {
    result = result.replace(` INLINE_${idx} `, `@${code}@`);
  });

  return result;
}
