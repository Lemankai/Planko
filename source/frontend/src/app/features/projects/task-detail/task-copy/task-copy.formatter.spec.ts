import { formatTask, markdownToTextile, CopyFormat, FormatInput } from './task-copy.formatter';
import { TaskDetail } from '../../../../core/models/task.model';
import { CustomFieldDefinition, CustomFieldValue } from '../../../../core/models/custom-field.model';

// Helper do budowania minimalnego TaskDetail i FormatInput
function make(opts: {
  task_number?: number;
  title?: string;
  description?: string;
  custom_fields?: CustomFieldValue[];
  includeDescription?: boolean;
  includedFieldIds?: Set<string>;
  format?: CopyFormat;
  definitions?: CustomFieldDefinition[];
  prefix?: string;
}): FormatInput {
  const task = {
    task_number: opts.task_number ?? 1,
    title: opts.title ?? 'Tytuł',
    description: opts.description ?? '',
    custom_fields: opts.custom_fields ?? [],
  } as Pick<TaskDetail, 'task_number' | 'title' | 'description' | 'custom_fields'>;

  return {
    task,
    definitions: opts.definitions ?? [],
    prefix: opts.prefix ?? 'TB',
    includeDescription: opts.includeDescription ?? false,
    includedFieldIds: opts.includedFieldIds ?? new Set(),
    format: opts.format ?? 'markdown',
  };
}

describe('formatTask', () => {

  // Spec 1: Tylko nagłówek, bez opisu, bez pól, format markdown
  it('Spec 1: nagłówek tylko, markdown → "# TB-1 Tytuł\\n"', () => {
    const result = formatTask(make({
      task_number: 1,
      title: 'Tytuł',
      description: '',
      custom_fields: [],
      includeDescription: false,
      includedFieldIds: new Set(),
      format: 'markdown',
    }));
    expect(result).toBe('# TB-1 Tytuł\n');
  });

  // Spec 2: Nagłówek + opis, format markdown → opis skopiowany verbatim
  it('Spec 2: nagłówek + opis markdown → opis verbatim', () => {
    const desc = '**Bold** _italic_ [link](http://x)\n- item';
    const result = formatTask(make({
      description: desc,
      includeDescription: true,
      format: 'markdown',
    }));
    expect(result).toBe(`# TB-1 Tytuł\n\n## Opis\n\n${desc}\n`);
  });

  // Spec 3: Nagłówek + opis, format textile → konwersja MD → Textile
  it('Spec 3: nagłówek + opis textile → konwersja MD', () => {
    const desc = '# Subnagłówek\n**bold** *italic* [label](http://x)\n- a\n- b';
    const result = formatTask(make({
      description: desc,
      includeDescription: true,
      format: 'textile',
    }));
    expect(result).toContain('h1. TB-1 Tytuł');
    expect(result).toContain('h2. Opis');
    expect(result).toContain('h1. Subnagłówek');
    expect(result).toContain('*bold*');
    expect(result).toContain('_italic_');
    expect(result).toContain('"label":http://x');
    // Listy nieuporządkowane: linie zaczynające się od "* a" i "* b"
    expect(result).toMatch(/^\* a$/m);
    expect(result).toMatch(/^\* b$/m);
  });

  // Spec 4: Pole multi_select z 3 wartościami
  it('Spec 4: multi_select z 3 wartościami, markdown i textile', () => {
    const defs: CustomFieldDefinition[] = [
      { id: 'f1', project_id: 'p1', name: 'Tagi', field_type: 'multi_select', entity_type: 'task', options: ['a', 'b', 'c'], sort_order: 0, created_at: '', updated_at: '' },
    ];
    const customFields: CustomFieldValue[] = [
      { id: 'v1', task_id: 't1', field_id: 'f1', field_name: 'Tagi', field_type: 'multi_select', value: JSON.stringify(['a', 'b', 'c']), created_at: '', updated_at: '' },
    ];

    // Markdown
    const mdResult = formatTask(make({
      custom_fields: customFields,
      definitions: defs,
      includedFieldIds: new Set(['f1']),
      format: 'markdown',
    }));
    expect(mdResult).toContain('## Tagi');
    expect(mdResult).toContain('- a\n- b\n- c');

    // Textile
    const txResult = formatTask(make({
      custom_fields: customFields,
      definitions: defs,
      includedFieldIds: new Set(['f1']),
      format: 'textile',
    }));
    expect(txResult).toContain('h2. Tagi');
    expect(txResult).toContain('* a\n* b\n* c');
  });

  // Spec 5: Pole type 'markdown' w trybie textile → konwersja wartości
  it('Spec 5: pole markdown w trybie textile → wartość skonwertowana do Textile', () => {
    const defs: CustomFieldDefinition[] = [
      { id: 'fm', project_id: 'p1', name: 'Notatki', field_type: 'markdown', entity_type: 'task', options: null, sort_order: 0, created_at: '', updated_at: '' },
    ];
    const customFields: CustomFieldValue[] = [
      { id: 'vm', task_id: 't1', field_id: 'fm', field_name: 'Notatki', field_type: 'markdown', value: '**X** *Y*', created_at: '', updated_at: '' },
    ];
    const result = formatTask(make({
      custom_fields: customFields,
      definitions: defs,
      includedFieldIds: new Set(['fm']),
      format: 'textile',
    }));
    expect(result).toContain('*X*');
    expect(result).toContain('_Y_');
  });

  // Spec 6: Pole typu 'diff' MUSI być pominięte nawet jeśli jego id jest w includedFieldIds
  it('Spec 6: pole diff pominięte mimo obecności w includedFieldIds', () => {
    const defs: CustomFieldDefinition[] = [
      { id: 'f1', project_id: 'p1', name: 'TextPole', field_type: 'text', entity_type: 'task', options: null, sort_order: 0, created_at: '', updated_at: '' },
      { id: 'fd', project_id: 'p1', name: 'Patch', field_type: 'diff', entity_type: 'task', options: null, sort_order: 1, created_at: '', updated_at: '' },
    ];
    const customFields: CustomFieldValue[] = [
      { id: 'v1', task_id: 't1', field_id: 'f1', field_name: 'TextPole', field_type: 'text', value: 'jakaś wartość', created_at: '', updated_at: '' },
      { id: 'vd', task_id: 't1', field_id: 'fd', field_name: 'Patch', field_type: 'diff', value: 'diff content', created_at: '', updated_at: '' },
    ];
    const result = formatTask(make({
      custom_fields: customFields,
      definitions: defs,
      includedFieldIds: new Set(['f1', 'fd']),
      format: 'markdown',
    }));
    expect(result).not.toContain('## Patch');
    expect(result).not.toContain('h2. Patch');
    expect(result).not.toContain('diff content');
  });

  // Spec 7: Puste wartości CF → _(puste)_
  it('Spec 7: puste wartości CF → _(puste)_', () => {
    const defs: CustomFieldDefinition[] = [
      { id: 'ft', project_id: 'p1', name: 'Pole tekstowe', field_type: 'text', entity_type: 'task', options: null, sort_order: 0, created_at: '', updated_at: '' },
      { id: 'fms', project_id: 'p1', name: 'MultiSelect', field_type: 'multi_select', entity_type: 'task', options: [], sort_order: 1, created_at: '', updated_at: '' },
      { id: 'fmissing', project_id: 'p1', name: 'BrakWartosci', field_type: 'text', entity_type: 'task', options: null, sort_order: 2, created_at: '', updated_at: '' },
    ];
    const customFields: CustomFieldValue[] = [
      { id: 'v1', task_id: 't1', field_id: 'ft', field_name: 'Pole tekstowe', field_type: 'text', value: '', created_at: '', updated_at: '' },
      { id: 'v2', task_id: 't1', field_id: 'fms', field_name: 'MultiSelect', field_type: 'multi_select', value: '[]', created_at: '', updated_at: '' },
      // fmissing: brak CustomFieldValue → powinno też renderować _(puste)_
    ];
    const result = formatTask(make({
      custom_fields: customFields,
      definitions: defs,
      includedFieldIds: new Set(['ft', 'fms', 'fmissing']),
      format: 'markdown',
    }));
    // Wszystkie trzy przypadki zwracają _(puste)_
    expect(result.match(/\\_\(puste\)\\_|_\(puste\)_/g)?.length ?? 0).toBeGreaterThanOrEqual(3);
  });

  // Spec 8: Nic nie zaznaczone → tylko nagłówek + \n
  it('Spec 8: brak zaznaczenia → tylko nagłówek', () => {
    const mdResult = formatTask(make({
      includeDescription: false,
      includedFieldIds: new Set(),
      format: 'markdown',
    }));
    expect(mdResult).toBe('# TB-1 Tytuł\n');

    const txResult = formatTask(make({
      includeDescription: false,
      includedFieldIds: new Set(),
      format: 'textile',
    }));
    expect(txResult).toBe('h1. TB-1 Tytuł\n');
  });

  // Spec 9: Fenced code block w textile mode — zachowany jako <pre><code>
  it('Spec 9: fenced code block w trybie textile → <pre><code>', () => {
    const desc = '```ts\nconst x = 1;\n```';
    const result = formatTask(make({
      description: desc,
      includeDescription: true,
      format: 'textile',
    }));
    expect(result).toContain('<pre><code class="ts">');
    expect(result).toContain('const x = 1;');
    expect(result).toContain('</code></pre>');
    // Linia z kodem nie może być zmieniona (brak podkreśleń/bold)
    expect(result).not.toContain('_x_');
  });

  // Spec 10: Zagnieżdżone wyróżnienia **_bold italic_** w trybie textile
  // Kolejność: najpierw ** → *, potem _ zostaje _
  // Oczekiwane: *_bold italic_*
  it('Spec 10: zagnieżdżone **_bold italic_** w textile → deterministyczny wynik *_bold italic_*', () => {
    const desc = '**_bold italic_**';
    const result = markdownToTextile(desc);
    // Zewnętrzne ** → *, wewnętrzne _ zostaje _ (nie jest konwertowane powtórnie)
    expect(result).toContain('*_bold italic_*');
  });

});
