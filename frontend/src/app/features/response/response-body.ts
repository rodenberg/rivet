import { Component, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Service as Sending, type BodyPage, type FilterResult } from '@backend/features/sending';
import { Service as Network } from '@backend/features/network';
import type { Response, StreamEvent } from '@backend/domain';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { ToastStore } from '@core/notifications/toast-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { formatBytes } from '@core/requests/request-model';
import { CodeEditor } from '@shared/editor/code-editor';
import { SelectMenu, type SelectMenuOption } from '@shared/select-menu';
import { IconButton } from '@shared/icon-button';
import { Icon } from '@shared/icon';
import { copyText } from '@shared/clipboard';
import type { EditorLanguage } from '@shared/editor/editor-setup';
import { JsonTree } from './json-tree';

type View = 'json' | 'xml' | 'html' | 'javascript' | 'text' | 'raw' | 'hex' | 'base64' | 'preview';

const VIEWS: SelectMenuOption<View>[] = [
  { value: 'json', label: 'JSON' },
  { value: 'xml', label: 'XML' },
  { value: 'html', label: 'HTML' },
  { value: 'javascript', label: 'JavaScript' },
  { value: 'text', label: 'Text' },
  { value: 'raw', label: 'Raw' },
  { value: 'hex', label: 'Hex' },
  { value: 'base64', label: 'Base64' },
  { value: 'preview', label: 'Preview' },
];

/** The first view, chosen from the content type. */
function viewFor(contentType: string): View {
  if (contentType.includes('json')) return 'json';
  if (contentType.includes('html')) return 'html';
  if (contentType.includes('xml')) return 'xml';
  if (contentType.includes('javascript')) return 'javascript';
  if (/^(image|audio|video)\//.test(contentType) || contentType === 'application/pdf') return 'preview';
  return 'text';
}

const DEFAULT_DISPLAY_LIMIT = 10 * 1024 * 1024;

/** The body of a response, in a view. */
@Component({
  selector: 'app-response-body',
  imports: [CodeEditor, SelectMenu, IconButton, Icon, JsonTree],
  template: `
    @if (streamEvents().length) {
      <div class="stream">
        <div class="stream-head"><span>Event</span><span>ID</span><span>Data</span><span>Time</span></div>
        @for (event of streamEvents(); track $index) {
          <div class="stream-row">
            <span class="event">{{ event.event }}</span>
            <span class="muted">{{ event.id }}</span>
            <span class="data">{{ event.data }}</span>
            <span class="muted">{{ time(event.receivedAt) }}</span>
          </div>
        }
      </div>
    } @else if (response().bodySize === 0) {
      <p class="state">The response has no body. Status {{ response().status }}.</p>
    } @else {
      <div class="toolbar">
        <app-select-menu label="View" [options]="views" [value]="view()" (valueChange)="setView($event)" />
        @if (filterLanguage()) {
          <div class="filter" [class.invalid]="!!filterError()">
            <app-icon name="filter" [size]="13" />
            <input [value]="filter()" [placeholder]="filterLanguage() === 'xpath' ? 'Filter with XPath, for example //item/sku' : 'Filter with JSONPath, for example $.items[*].sku'" (input)="setFilter($any($event.target).value)" spellcheck="false" />
          </div>
        } @else {
          <span class="spacer"></span>
        }
        <app-icon-button icon="search" label="Search (Cmd+F)" (pressed)="search()" />
        <app-icon-button icon="copy" label="Copy the body" (pressed)="copy()" />
        <app-icon-button icon="downloadSimple" label="Save the full body to a file" (pressed)="save()" />
      </div>
      @if (filterError()) {
        <p class="filter-error">{{ filterError() }}</p>
      }
      @if (page()?.truncated && !filterResult()) {
        <div class="banner">
          Showing the first {{ format(page()!.length) }} of {{ format(page()!.totalSize) }}.
          <button class="link-button" type="button" (click)="save()">Save to a file</button>
          <button class="link-button" type="button" (click)="openAnyway()">Open anyway</button>
        </div>
      }
      @if (view() === 'preview') {
        <div class="preview">
          @switch (previewKind()) {
            @case ('image') {
              <img [src]="mediaURL()" alt="The response image" />
            }
            @case ('pdf') {
              <iframe [src]="mediaURL()" title="The response document"></iframe>
            }
            @case ('audio') {
              <audio [src]="mediaURL()" controls></audio>
            }
            @case ('video') {
              <video [src]="mediaURL()" controls></video>
            }
            @case ('json') {
              <div class="tree"><app-json-tree [value]="parsedJson()" (assert)="assertValue($event)" /></div>
            }
            @default {
              <div class="html-tools">
                <label class="check-row"><input type="checkbox" class="switch" [checked]="scriptsAllowed()" (change)="scriptsAllowed.set($any($event.target).checked)" /> <span>Run the page's scripts</span></label>
              </div>
              <iframe class="html" [attr.sandbox]="scriptsAllowed() ? 'allow-scripts' : ''" [srcdoc]="page()?.text ?? ''" title="The response page"></iframe>
            }
          }
        </div>
      } @else if (page()?.binary && (view() === 'text' || view() === 'raw')) {
        <div class="state binary">
          <app-icon name="file" [size]="28" />
          <span>{{ response().contentType || 'Binary data' }}, {{ format(response().bodySize) }}</span>
          <span class="actions">
            <button class="button small" type="button" (click)="setView('hex')">Show as hex</button>
            <button class="button small" type="button" (click)="save()">Save to a file</button>
          </span>
        </div>
      } @else {
        <app-code-editor #editor class="editor" [value]="shownText()" [language]="language()" label="Response body" [readOnly]="true" [wrap]="view() === 'base64' || view() === 'text'" [variables]="false" />
      }
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      min-height: 0;
    }
    .toolbar {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      margin-bottom: var(--space-4);
    }
    .filter {
      display: flex;
      flex: 1;
      align-items: center;
      gap: var(--space-3);
      min-width: 0;
      height: 28px;
      padding: 0 var(--space-4);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-field);
      color: var(--color-text-subtle);
    }
    .filter.invalid {
      border-color: var(--color-danger);
    }
    .filter input {
      flex: 1;
      min-width: 0;
      border: none;
      background: none;
      color: var(--color-text-strong);
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      outline: none;
    }
    .filter-error {
      margin: 0 0 var(--space-3);
      color: var(--color-danger);
      font-size: var(--text-xs);
    }
    .banner {
      display: flex;
      align-items: center;
      gap: var(--space-5);
      margin-bottom: var(--space-3);
      padding: var(--space-3) var(--space-5);
      border-radius: var(--radius-md);
      background: color-mix(in srgb, var(--color-warning) 14%, transparent);
      font-size: var(--text-sm);
    }
    .banner .link-button {
      color: var(--color-accent);
    }
    .editor {
      flex: 1;
      min-height: 0;
      margin: 0 calc(var(--space-6) * -1);
    }
    .state {
      color: var(--color-text-muted);
    }
    .binary {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: var(--space-4);
      margin-top: var(--space-8);
    }
    .actions {
      display: flex;
      gap: var(--space-3);
    }
    .preview {
      display: flex;
      flex: 1;
      flex-direction: column;
      min-height: 0;
      overflow: auto;
    }
    .preview img,
    .preview video {
      max-width: 100%;
      object-fit: contain;
    }
    .preview iframe {
      flex: 1;
      width: 100%;
      min-height: 300px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: #fff;
    }
    .html-tools {
      margin-bottom: var(--space-3);
    }
    .html-tools .check-row {
      justify-content: flex-start;
      gap: var(--space-4);
      font-size: var(--text-sm);
    }
    .tree {
      margin-left: -14px;
    }
    .stream {
      display: grid;
      grid-template-columns: max-content max-content minmax(0, 1fr) max-content;
      gap: 0 var(--space-6);
      align-content: start;
      overflow: auto;
      font-size: var(--text-sm);
    }
    .stream-head,
    .stream-row {
      display: contents;
    }
    .stream-head > span {
      padding: var(--space-3) 0;
      border-bottom: 1px solid var(--color-border);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      font-weight: 600;
      text-transform: uppercase;
    }
    .stream-row > span {
      padding: var(--space-3) 0;
      border-bottom: 1px solid var(--color-border);
      font-family: var(--font-mono);
      word-break: break-all;
    }
    .event {
      color: var(--color-accent);
    }
  `,
})
export class ResponseBody {
  readonly sendIdentifier = input.required<string>();
  readonly response = input.required<Response>();
  readonly streamEvents = input<StreamEvent[]>([]);
  readonly tabIdentifier = input('');

  private readonly toasts = inject(ToastStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly tabs = inject(TabsStore);
  protected readonly views = VIEWS;
  protected readonly format = formatBytes;
  protected readonly chosenView = signal<View | undefined>(undefined);
  protected readonly view = computed<View>(() => this.chosenView() ?? viewFor(this.response().contentType));
  protected readonly page = signal<BodyPage | undefined>(undefined);
  protected readonly filter = signal('');
  protected readonly filterResult = signal<FilterResult | undefined>(undefined);
  protected readonly filterError = computed(() => this.filterResult()?.error ?? '');
  protected readonly scriptsAllowed = signal(false);
  private displayLimit = DEFAULT_DISPLAY_LIMIT;
  private limit = signal(DEFAULT_DISPLAY_LIMIT);
  private filterTimer: ReturnType<typeof setTimeout> | undefined;

  protected readonly filterLanguage = computed(() => (this.view() === 'json' ? 'jsonpath' : this.view() === 'xml' ? 'xpath' : ''));
  protected readonly language = computed<EditorLanguage>(() => {
    if (this.filterResult() && !this.filterError() && this.view() === 'json') return 'json';
    switch (this.view()) {
      case 'json':
        return 'json';
      case 'xml':
        return 'xml';
      case 'html':
        return 'html';
      case 'javascript':
        return 'javascript';
    }
    return 'text';
  });
  protected readonly shownText = computed(() => {
    const result = this.filterResult();
    if (result && !result.error && this.filter().trim()) return result.text;
    return this.page()?.text ?? '';
  });
  protected readonly previewKind = computed(() => {
    const type = this.response().contentType;
    if (type.startsWith('image/')) return 'image';
    if (type === 'application/pdf') return 'pdf';
    if (type.startsWith('audio/')) return 'audio';
    if (type.startsWith('video/')) return 'video';
    if (type.includes('json')) return 'json';
    return 'html';
  });
  protected readonly parsedJson = computed(() => {
    try {
      return JSON.parse(this.page()?.text ?? 'null');
    } catch {
      return this.page()?.text;
    }
  });
  protected readonly mediaURL = computed(() => `/rivet-response/${this.sendIdentifier()}`);

  constructor() {
    void Network.RequestSettings().then((settings) => {
      this.displayLimit = settings.displayLimitBytes;
      this.limit.set(settings.displayLimitBytes);
    });
    effect(() => {
      const identifier = this.sendIdentifier();
      const view = this.view();
      const limit = this.limit();
      this.response();
      untracked(() => void this.load(identifier, view, limit));
    });
    effect(() => {
      // A new response clears the filter result, and the filter runs again.
      this.sendIdentifier();
      untracked(() => this.runFilter());
    });
  }

  private async load(identifier: string, view: View, limit: number): Promise<void> {
    if (!identifier || this.response().bodySize === 0) {
      this.page.set(undefined);
      return;
    }
    const backendView = view === 'hex' ? 'hex' : view === 'base64' ? 'base64' : view === 'raw' || view === 'text' || view === 'preview' ? 'text' : 'pretty';
    try {
      this.page.set(await Sending.ResponseBody(identifier, backendView, 0, view === 'hex' ? Math.min(limit, 1024 * 1024) : limit));
    } catch (error) {
      this.page.set({ text: '', offset: 0, length: 0, totalSize: 0, truncated: false, binary: false, invalid: false });
      this.toasts.showFailure(error);
    }
  }

  protected setView(view: View): void {
    this.chosenView.set(view);
    this.filter.set('');
    this.filterResult.set(undefined);
  }

  protected setFilter(value: string): void {
    this.filter.set(value);
    clearTimeout(this.filterTimer);
    this.filterTimer = setTimeout(() => this.runFilter(), 250);
  }

  private async runFilter(): Promise<void> {
    const expression = this.filter().trim();
    if (!expression || !this.filterLanguage()) {
      this.filterResult.set(undefined);
      return;
    }
    this.filterResult.set(await Sending.FilterBody(this.sendIdentifier(), this.filterLanguage(), expression));
  }

  protected openAnyway(): void {
    this.limit.set(this.page()?.totalSize ?? this.displayLimit);
  }

  private readonly editor = viewChild<CodeEditor>('editor');

  protected search(): void {
    this.editor()?.mounted()?.openSearch();
  }

  protected async copy(): Promise<void> {
    await copyText(this.shownText());
    this.toasts.show('The body is copied.', 'success');
  }

  protected async save(): Promise<void> {
    const extension = this.response().contentType.split('/')[1]?.split('+')[0] ?? 'txt';
    try {
      const path = await Sending.SaveBody(this.sendIdentifier(), `response.${extension}`);
      if (path) this.toasts.show(`Saved to ${path}`, 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected assertValue(selection: { expression: string; value: string; event: MouseEvent }): void {
    this.menus.openAt(selection.event, [
      {
        label: 'Assert this value',
        icon: 'flask',
        run: () => {
          this.tabs.updateDraft(this.tabIdentifier(), (request) => ({
            ...request,
            assertions: [...(request.assertions ?? []), { expression: selection.expression, operator: 'eq', value: selection.value, disabled: false }],
          }));
          this.toasts.show(`Added: ${selection.expression} equals ${selection.value}`, 'success');
        },
      },
      { label: 'Copy the path', icon: 'copy', run: () => void copyText(selection.expression) },
      { label: 'Copy the value', icon: 'copy', run: () => void copyText(selection.value) },
    ]);
  }

  protected time(value: string): string {
    return new Date(value).toLocaleTimeString();
  }
}
