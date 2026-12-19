import { Component, computed, inject, signal } from '@angular/core';
import { ApplicationService } from '@backend/app';
import type { EnvironmentReference } from '@backend/domain';
import { Service as Importing, type Found, type Input, type Report } from '@backend/features/importing';
import { Service as General } from '@backend/features/general';
import { PanelsStore } from '@core/workspace/panels-store';
import { CollectionsStore } from '@core/collections/collections-store';
import { EnvironmentsStore } from '@core/environments/environments-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { ToastStore } from '@core/notifications/toast-store';
import { readFailure } from '@core/runtime/failure';
import { DialogFrame } from '@shared/dialog-frame';
import { FileDrop } from '@shared/file-drop';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { contentsOf, defaultTarget, importLabel, NEW_COLLECTION, onlyEnvironments, type ImportEntry } from './import-plan';

const DETECT_DELAY_MILLISECONDS = 400;
const FORMATS = ['Postman collection v2.1', 'Postman environment', 'OpenAPI 3', 'Swagger 2.0', 'cURL', 'Bruno environment'];

/**
 * Import: files, a whole folder, a URL or pasted text, recognised before
 * anything is written.
 */
@Component({
  selector: 'app-import-dialog',
  imports: [DialogFrame, FileDrop, Icon, IconButton],
  template: `
    <app-dialog-frame title="Import" [width]="680" (closed)="panels.importOpen.set(false)">
      <div class="body" appFileDrop="import" (filesDropped)="add($event)">
        @if (report(); as report) {
          <div class="report">
            <app-icon name="passed" [size]="28" />
            <strong>{{ report.collectionName ? 'Imported into ' + report.collectionName : 'Imported' }}</strong>
            <p>{{ reportText(report) }}</p>
            @if (nowInUse()) {
              <p>The environment {{ nowInUse() }} is now in use.</p>
            }
            @if (report.translated) {
              <p class="muted">{{ report.translated }} Postman script calls were translated to bru.</p>
            }
            @for (note of report.notes ?? []; track $index) {
              <p class="note"><app-icon name="warning" [size]="14" /> {{ note }}</p>
            }
          </div>
        } @else {
          <div class="drop" [class.compact]="entries().length > 0">
            <app-icon name="fileUpload" [size]="entries().length ? 18 : 26" />
            <strong>{{ entries().length ? 'Drop more files here' : 'Drop files or a folder here' }}</strong>
            <span class="choose">
              <button class="button" type="button" (click)="chooseFiles()">Choose files…</button>
              <button class="button" type="button" (click)="chooseFolder()">Choose a folder…</button>
            </span>
          </div>
          @if (!fromFiles()) {
            <label class="field">
              <span class="field-label">Or paste a cURL command, a URL to fetch, or raw JSON or YAML</span>
              <textarea class="text-area monospace" spellcheck="false" [value]="text()" (input)="setText($any($event.target).value)" placeholder="curl https://api.example.com/v1/orders -H 'Accept: application/json'"></textarea>
            </label>
          }
          @if (detecting()) {
            <p class="muted">Reading…</p>
          }
          @for (problem of problems(); track $index) {
            <p class="detection error"><app-icon name="warningCircle" [size]="15" /> {{ problem }}</p>
          }
          @if (entries().length) {
            <ul class="entries">
              @for (entry of entries(); track entry.key) {
                <li>
                  <app-icon [name]="isEnvironment(entry) ? 'globe' : 'stack'" [size]="16" />
                  <div>
                    <strong>{{ entry.preview.name }}</strong>
                    <p>{{ entry.preview.format }} · {{ contents(entry.preview) }}{{ entry.preview.translated ? ' · ' + entry.preview.translated + ' script calls translated' : '' }}</p>
                    @for (note of entry.preview.notes ?? []; track $index) {
                      <p class="note"><app-icon name="warning" [size]="13" /> {{ note }}</p>
                    }
                  </div>
                  @if (fromFiles()) {
                    <app-icon-button icon="close" label="Leave this one out" [size]="13" (pressed)="leaveOut(entry.key)" />
                  }
                </li>
              }
            </ul>
            @if (apis().length) {
            <div class="target form-grid">
              <label class="field"><span class="field-label">Import into</span>
                <select class="text-input" (change)="chosenTarget.set($any($event.target).value)">
                  <option [value]="NEW" [selected]="target() === NEW">{{ apis().length > 1 ? 'A new collection for each' : 'A new collection' }}</option>
                  @for (collection of writable(); track collection.identifier) {
                    <option [value]="collection.identifier" [selected]="collection.identifier === target()">{{ collection.name }}</option>
                  }
                </select>
              </label>
              @if (target() === NEW) {
                @if (apis().length === 1) {
                  <label class="field"><span class="field-label">Name</span><input class="text-input" [value]="name() ?? apis()[0].preview.name" (input)="name.set($any($event.target).value)" /></label>
                }
                <div class="field wide"><span class="field-label">In the folder</span>
                  <span class="folder"><span class="monospace">{{ parent() }}</span><button class="button small" type="button" (click)="chooseParent()">Change…</button></span>
                </div>
              }
              @if (singleRequest(); as request) {
                <label class="field"><span class="field-label">Request name</span><input class="text-input" [value]="requestName() ?? request.name" (input)="requestName.set($any($event.target).value)" /></label>
              }
            </div>
            }
          } @else {
            <div class="formats">
              @for (format of formats; track format) {
                <span class="chip">{{ format }}</span>
              }
            </div>
          }
        }
      </div>
      <div dialog-footer>
        @if (report(); as report) {
          @if (report.firstRequest) {
            <button class="button" type="button" (click)="openFirst()">Open the first request</button>
          }
          <button class="button primary" type="button" (click)="panels.importOpen.set(false)">Done</button>
        } @else {
          <button class="button" type="button" (click)="panels.importOpen.set(false)">Cancel</button>
          <button class="button primary" type="button" data-save [disabled]="!entries().length || importing()" (click)="import()">{{ importing() ? 'Importing…' : label() }}</button>
        }
      </div>
    </app-dialog-frame>
  `,
  styleUrl: './import-dialog.css',
})
export class ImportDialog {
  protected readonly panels = inject(PanelsStore);
  private readonly collections = inject(CollectionsStore);
  private readonly environments = inject(EnvironmentsStore);
  private readonly tabs = inject(TabsStore);
  private readonly toasts = inject(ToastStore);
  protected readonly NEW = NEW_COLLECTION;
  protected readonly formats = FORMATS;
  protected readonly contents = contentsOf;
  protected readonly isEnvironment = onlyEnvironments;

  protected readonly text = signal(this.panels.importText());
  protected readonly entries = signal<ImportEntry[]>([]);
  /** Whether the entries come from files rather than the text field. */
  protected readonly fromFiles = computed(() => this.entries().some((entry) => entry.input.path !== ''));
  protected readonly problems = signal<string[]>([]);
  protected readonly detecting = signal(false);
  protected readonly importing = signal(false);
  protected readonly report = signal<Report | undefined>(undefined);
  protected readonly nowInUse = signal('');
  /** Undefined until the user types or chooses something else. */
  protected readonly chosenTarget = signal<string | undefined>(undefined);
  protected readonly name = signal<string | undefined>(undefined);
  protected readonly requestName = signal<string | undefined>(undefined);
  protected readonly parent = signal('');

  protected readonly writable = computed(() => this.collections.collections().filter((summary) => !summary.missing && !summary.readOnly));
  protected readonly apis = computed(() => this.entries().filter((entry) => !onlyEnvironments(entry)));
  protected readonly singleRequest = computed(() => (this.entries().length === 1 ? this.entries()[0].preview.request : null));
  protected readonly label = computed(() => importLabel(this.entries()));
  protected readonly target = computed(() => {
    const identifiers = this.writable().map((summary) => summary.identifier);
    const chosen = this.chosenTarget();
    // A choice stops counting when what is imported no longer offers it.
    if (chosen && (chosen === NEW_COLLECTION || identifiers.includes(chosen))) return chosen;
    return defaultTarget(this.entries(), this.tabs.focused()?.collectionIdentifier ?? '', identifiers);
  });
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    void General.Settings().then((settings) => this.parent.set(settings.defaultCollectionFolder));
    this.take(this.panels.importFiles());
    if (this.text()) this.setText(this.text());
  }

  protected setText(text: string): void {
    this.text.set(text);
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.detect(), DETECT_DELAY_MILLISECONDS);
  }

  private async detect(): Promise<void> {
    const text = this.text();
    const trimmed = text.trim();
    this.problems.set([]);
    if (!trimmed) {
      this.entries.set([]);
      return;
    }
    const isURL = /^https?:\/\/\S+$/.test(trimmed);
    const input: Input = { path: '', url: isURL ? trimmed : '', text: isURL ? '' : text };
    this.detecting.set(true);
    try {
      const preview = await Importing.Detect(input);
      // Files may have been dropped, or the text edited, meanwhile.
      if (this.text() === text && !this.fromFiles()) this.entries.set([{ key: 'text', input, preview }]);
    } catch (error) {
      if (this.text() !== text || this.fromFiles()) return;
      this.entries.set([]);
      this.problems.set([readFailure(error).message]);
    } finally {
      this.detecting.set(false);
    }
  }

  protected async chooseFiles(): Promise<void> {
    await this.add((await ApplicationService.ChooseFiles('Choose files to import')) ?? []);
  }

  protected async chooseFolder(): Promise<void> {
    const folder = await ApplicationService.ChooseFolder('Choose a folder to import from', '');
    if (folder) await this.add([folder]);
  }

  /** Looks at dropped or chosen files and folders, and lists what they hold. */
  protected async add(paths: string[]): Promise<void> {
    if (!paths.length) return;
    this.report.set(undefined);
    this.detecting.set(true);
    try {
      const found = (await Importing.Inspect(paths)) ?? [];
      this.take(found);
      this.problems.set(found.filter((item) => item.kind === 'unsupported').map((item) => item.message));
      for (const item of found.filter((candidate) => candidate.kind === 'collection')) {
        // Already a collection: there is nothing to convert, it just opens.
        const summary = await this.collections.open(item.path);
        if (summary) this.toasts.show(`${summary.name} is already a collection, so it was opened.`, 'success');
      }
    } catch (error) {
      this.toasts.showFailure(error);
    } finally {
      this.detecting.set(false);
    }
  }

  private take(found: Found[]): void {
    const added = found.flatMap((item) => (item.preview ? [{ key: item.path, input: { path: item.path, url: '', text: '' }, preview: item.preview }] : []));
    if (!added.length) return;
    this.text.set('');
    this.entries.update((entries) => {
      const files = entries.filter((entry) => entry.input.path && !added.some((other) => other.key === entry.key));
      return [...files, ...added];
    });
  }

  protected leaveOut(key: string): void {
    this.entries.update((entries) => entries.filter((entry) => entry.key !== key));
  }

  protected async chooseParent(): Promise<void> {
    const folder = await ApplicationService.ChooseFolder('Where to create the collection', this.parent());
    if (folder) this.parent.set(folder);
  }

  /** Requests go where the user says; environment files join the one list. */
  protected async import(): Promise<void> {
    this.importing.set(true);
    const total: Report = { collectionIdentifier: '', collectionName: '', requests: 0, folders: 0, environments: 0, translated: 0, notes: [], firstRequest: '' };
    const target = this.target();
    const imported: EnvironmentReference[] = [];
    let failed = 0;
    const ordered = [...this.apis(), ...this.entries().filter(onlyEnvironments)];
    for (const entry of ordered) {
      const environment = onlyEnvironments(entry);
      const isNew = target === NEW_COLLECTION && !environment;
      try {
        const report = await Importing.Import(entry.input, {
          mode: environment ? 'global' : isNew ? 'new' : 'existing',
          name: this.apis().length === 1 ? (this.name() ?? '') : '',
          parentFolder: this.parent(),
          collectionIdentifier: isNew || environment ? '' : target,
          folderPath: '',
          requestName: this.requestName() ?? '',
        });
        add(total, report);
        if (report.environments === 1) imported.push({ collectionIdentifier: report.collectionIdentifier, name: entry.preview.name });
      } catch (error) {
        failed++;
        total.notes = [...(total.notes ?? []), `${entry.preview.name}: ${readFailure(error).message}`];
      }
    }
    await this.collections.load();
    await this.useOnlyEnvironment(imported, total);
    this.importing.set(false);
    if (failed === ordered.length) {
      this.problems.set(total.notes ?? []);
      return;
    }
    this.report.set(total);
  }

  /** The one environment an import brought is put in use right away. */
  private async useOnlyEnvironment(imported: EnvironmentReference[], total: Report): Promise<void> {
    if (total.environments !== 1) return;
    await this.environments.load();
    const [reference] = imported;
    const inCollection = this.environments.list().filter((environment) => environment.collectionIdentifier === reference.collectionIdentifier);
    // An API description names its environment after a server, not itself.
    const environment = inCollection.find((candidate) => candidate.name === reference.name) ?? (reference.collectionIdentifier && inCollection.length === 1 ? inCollection[0] : undefined);
    if (!environment) return;
    await this.environments.use(environment);
    this.nowInUse.set(environment.name);
  }

  protected reportText(report: Report): string {
    return contentsOf({ ...report, format: '', name: '', request: null, summary: '' });
  }

  protected async openFirst(): Promise<void> {
    const report = this.report();
    if (!report?.firstRequest) return;
    this.panels.importOpen.set(false);
    await this.collections.reveal(report.collectionIdentifier, report.firstRequest);
    await this.tabs.openRequest(report.collectionIdentifier, report.firstRequest);
  }
}

/** Adds the report of one entry to the whole. */
function add(total: Report, report: Report): void {
  if (!total.firstRequest && report.firstRequest) {
    total.firstRequest = report.firstRequest;
    total.collectionIdentifier = report.collectionIdentifier;
  }
  if (report.collectionName && !total.collectionName.split(', ').includes(report.collectionName)) {
    total.collectionName = [total.collectionName, report.collectionName].filter(Boolean).join(', ');
  }
  total.requests += report.requests;
  total.folders += report.folders;
  total.environments += report.environments;
  total.translated += report.translated;
  total.notes = [...(total.notes ?? []), ...(report.notes ?? [])];
}
