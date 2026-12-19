import { Component, computed, effect, inject, signal } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { Service as Environments, type Listed } from '@backend/features/environments';
import { Service as Importing } from '@backend/features/importing';
import { Service as Exporting } from '@backend/features/exporting';
import { ValueType, type Environment, type EnvironmentReference, type EnvironmentVariable } from '@backend/domain';
import { EnvironmentsStore, ENVIRONMENT_COLORS, IN_APP, environmentColor, environmentKey, whereIfNeeded } from '@core/environments/environments-store';
import { plainSecrets } from '@core/environments/looks-secret';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { TextPromptStore } from '@core/dialogs/text-prompt-store';
import { ToastStore } from '@core/notifications/toast-store';
import { readFailure } from '@core/runtime/failure';
import { DialogFrame } from '@shared/dialog-frame';
import { EmptyState } from '@shared/empty-state';
import { FileDrop } from '@shared/file-drop';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { VariableField } from '@shared/editor/variable-field';

const NAME_PATTERN = /^[A-Za-z0-9_.-]+$/;
const REVEAL_MILLISECONDS = 10000;

/**
 * Every environment in one list. The one picked is the one in use, and the
 * one shown for editing. Edits have a Save button, because a half-edited
 * environment should not be used.
 */
@Component({
  selector: 'app-environments-dialog',
  imports: [DialogFrame, EmptyState, FileDrop, Icon, IconButton, VariableField],
  template: `
    <app-dialog-frame title="Environments" [width]="1040" [flush]="true" (closed)="close()">
      <div class="layout" appFileDrop="environments" (filesDropped)="dropped($event)">
        <nav class="list">
          <div class="entries" role="listbox" aria-label="Environments">
            @for (environment of store.list(); track environmentKey(environment)) {
              <button type="button" class="entry" role="option" [attr.aria-selected]="environment.active" [class.selected]="environment.active" [disabled]="!!environment.problem" [title]="environment.problem ? 'Its file could not be read: ' + environment.problem : environment.name" (click)="pick(environment)">
                <app-icon class="mark" name="check" [size]="13" />
                <span class="swatch" [style.background]="color(environment.color)"></span>
                <span class="entry-name">{{ environment.name }}</span>
                <span class="where">{{ where(environment) }}</span>
              </button>
            }
            <button type="button" class="entry none" role="option" [attr.aria-selected]="!store.active()" [class.selected]="!store.active()" (click)="pick(undefined)">
              <app-icon class="mark" name="check" [size]="13" />
              <span class="entry-name">No environment</span>
            </button>
          </div>
          <div class="list-actions">
            <button class="button" type="button" (click)="create()"><app-icon name="plus" [size]="13" /> New</button>
            <button class="button" type="button" (click)="importFiles()"><app-icon name="download" [size]="13" /> Import</button>
          </div>
        </nav>
        <section class="editor">
          @if (draft(); as draft) {
            <div class="toolbar">
              <input class="text-input name" [value]="draft.name" (input)="update({ name: $any($event.target).value })" aria-label="Name" />
              <span class="spacer"></span>
              <app-icon-button icon="copy" label="Clone" (pressed)="clone()" />
              <app-icon-button icon="export" label="Export" (pressed)="exportEnvironment()" />
              <app-icon-button icon="trash" label="Delete the environment" tone="danger" (pressed)="remove()" />
            </div>
            <div class="properties">
              <span class="field-label">Color</span>
              <div class="swatches">
                @for (swatch of colors; track swatch.name) {
                  <button type="button" class="swatch-button" [class.chosen]="draft.color === swatch.name" [style.background]="swatch.value" [attr.aria-label]="swatch.name" [title]="swatch.name" (click)="update({ color: swatch.name })"></button>
                }
              </div>
              @if (siblings().length) {
                <label class="inherits">
                  <span class="field-label">Inherits from</span>
                  <select class="text-input" (change)="update({ extends: $any($event.target).value })">
                    <option value="" [selected]="!draft.extends">Nothing</option>
                    @for (environment of siblings(); track environment.name) {
                      <option [value]="environment.name" [selected]="environment.name === draft.extends">{{ environment.name }}</option>
                    }
                  </select>
                </label>
              }
            </div>
            @if (exposed().length) {
              <div class="exposed">
                <app-icon name="warning" [size]="16" />
                <span>{{ exposedText() }}</span>
                <button type="button" class="button" (click)="protect()">Move to the Keychain</button>
              </div>
            }
            <div class="table">
              <span class="head"></span><span class="head">Name</span><span class="head">Value</span><span class="head center">Secret</span><span class="head"></span>
              @for (variable of draft.variables ?? []; track $index; let index = $index) {
                <span class="cell center"><input type="checkbox" [checked]="!variable.disabled" (change)="updateVariable(index, { disabled: !$any($event.target).checked })" /></span>
                <span class="cell"><input class="plain monospace" [class.invalid]="nameProblem(variable.name, index)" [value]="variable.name" (input)="updateVariable(index, { name: $any($event.target).value })" [title]="nameProblem(variable.name, index) ?? ''" /></span>
                <span class="cell">
                  @if (variable.secret && !revealed().has(index) && !variable.secretChanged) {
                    <span class="dots">{{ variable.secretSet ? '••••••••••••••••' : 'not set' }}</span>
                    <app-icon-button icon="show" label="Reveal for ten seconds" [size]="14" (pressed)="reveal(index)" />
                  } @else {
                    <app-variable-field bare [value]="variable.value" label="Value" [placeholder]="variable.secret ? 'The secret value' : 'Value'" (valueChange)="updateVariable(index, { value: $event, secretChanged: variable.secret })" />
                  }
                </span>
                <span class="cell center"><input type="checkbox" class="switch" [checked]="variable.secret" (change)="setSecret(index, $any($event.target).checked)" /></span>
                <span class="cell"><app-icon-button icon="trash" label="Delete the variable" [size]="14" (pressed)="removeVariable(index)" /></span>
              }
            </div>
            <button class="button add" type="button" (click)="addVariable()"><app-icon name="plus" [size]="13" /> Add a variable</button>
            @if (inherited().length) {
              <h4>Inherited from {{ draft.extends }}</h4>
              @for (variable of inherited(); track variable.name) {
                <div class="inherited"><span class="monospace">{{ variable.name }}</span><span class="monospace muted">{{ variable.secret ? '••••••••' : variable.value }}</span></div>
              }
            }
            <div class="note"><app-icon name="lock" [size]="15" /> {{ selection()?.collectionIdentifier ? 'The file is in the folder of ' + selection()!.collectionName + '. ' : '' }}Turn on Secret for passwords and tokens: they go in the macOS Keychain, not in the file.</div>
          } @else {
            <app-empty-state icon="globe" [title]="store.list().length ? 'No environment in use' : 'No environments yet'" description="An environment is a named set of variables, such as the address and the token of staging or production. Every request uses the one picked here or in the title bar.">
              <div class="empty-actions">
                <button class="button" [class.primary]="!store.list().length" type="button" (click)="create()">New environment</button>
                <button class="button" type="button" (click)="importFiles()">Import…</button>
              </div>
              <p class="drop-note">Or drop Postman or Bruno environment files here.</p>
            </app-empty-state>
          }
        </section>
      </div>
      <div dialog-footer>
        <span class="footer-hint">Use a variable as <code>{{ '{{baseUrl}}' }}</code> in a URL, header, body or script.</span>
        @if (dirty()) {
          <button class="button" type="button" (click)="close()">Cancel</button>
          <button class="button primary" type="button" data-save [disabled]="!!problem()" [title]="problem() ?? ''" (click)="save()">Save</button>
        } @else {
          @if (draft()) {
            <span class="saved"><app-icon name="check" [size]="13" /> Saved</span>
          }
          <button class="button primary" type="button" (click)="close()">Done</button>
        }
      </div>
    </app-dialog-frame>
  `,
  styleUrl: './environments-dialog.css',
})
export class EnvironmentsDialog {
  protected readonly store = inject(EnvironmentsStore);
  private readonly confirmation = inject(ConfirmationStore);
  private readonly prompts = inject(TextPromptStore);
  private readonly toasts = inject(ToastStore);
  protected readonly colors = ENVIRONMENT_COLORS;
  protected readonly environmentKey = environmentKey;

  /** The environment being edited, as it was listed. */
  protected readonly selection = signal<Listed | undefined>(undefined);
  protected readonly saved = signal<Environment | undefined>(undefined);
  protected readonly draft = signal<Environment | undefined>(undefined);
  protected readonly revealed = signal(new Set<number>());
  protected readonly inherited = signal<EnvironmentVariable[]>([]);
  protected readonly dirty = computed(() => JSON.stringify(this.draft()) !== JSON.stringify(this.saved()));
  /** Those it can inherit from: their files are in the same place. */
  protected readonly siblings = computed<Listed[]>(() => {
    const selection = this.selection();
    return selection ? this.store.list().filter((environment) => environment.collectionIdentifier === selection.collectionIdentifier && environment.name !== selection.name) : [];
  });
  /** The variables that look like passwords and are saved as plain text. */
  protected readonly exposed = computed(() => plainSecrets(this.draft()?.variables ?? []));
  protected readonly exposedText = computed(() => {
    const names = this.exposed().map((index) => this.draft()!.variables![index].name);
    return names.length === 1 ? `${names[0]} looks like a password or a token, and is saved as plain text.` : `${names.slice(0, -1).join(', ')} and ${names.at(-1)} look like passwords or tokens, and are saved as plain text.`;
  });
  protected readonly problem = computed(() => {
    const variables = this.draft()?.variables ?? [];
    return variables.map((variable, index) => this.nameProblem(variable.name, index)).find(Boolean);
  });

  constructor() {
    const create = this.store.createOnOpen();
    this.store.createOnOpen.set(false);
    void this.store.load().then(async () => {
      await this.show(this.store.active());
      if (create) await this.create();
    });
    effect(() => {
      const draft = this.draft();
      const selection = this.selection();
      if (!draft?.extends || !selection) {
        this.inherited.set([]);
        return;
      }
      void Environments.Read(selection.collectionIdentifier, draft.extends).then(
        (parent) => this.inherited.set((parent.variables ?? []).filter((variable) => !(draft.variables ?? []).some((own) => own.name === variable.name))),
        () => this.inherited.set([]),
      );
    });
  }

  protected color(value: string): string {
    return environmentColor(value);
  }

  protected where(environment: Listed): string {
    return whereIfNeeded(environment, this.store.list());
  }

  /** Uses an environment, or none, and shows it. */
  protected async pick(environment: EnvironmentReference | undefined): Promise<void> {
    if (!(await this.mayLeave())) return;
    await this.store.use(environment);
    await this.show(this.store.active());
  }

  /** Asks before unsaved edits are lost. */
  private async mayLeave(): Promise<boolean> {
    return !this.dirty() || (await this.confirmation.ask({ title: 'Discard the changes?', message: `${this.selection()?.name} has unsaved changes.`, confirmLabel: 'Discard', tone: 'danger' }));
  }

  /** Reads an environment into the editor. */
  private async show(environment: Listed | undefined): Promise<void> {
    this.revealed.set(new Set());
    this.selection.set(environment);
    if (!environment) {
      this.saved.set(undefined);
      this.draft.set(undefined);
      return;
    }
    try {
      const read = await Environments.Read(environment.collectionIdentifier, environment.name);
      const normalized = { ...read, variables: read.variables ?? [] };
      this.saved.set(structuredClone(normalized));
      this.draft.set(normalized);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected update(change: Partial<Environment>): void {
    this.draft.update((draft) => (draft ? { ...draft, ...change } : draft));
  }

  protected updateVariable(index: number, change: Partial<EnvironmentVariable>): void {
    this.update({ variables: (this.draft()?.variables ?? []).map((variable, position) => (position === index ? { ...variable, ...change } : variable)) });
  }

  protected setSecret(index: number, secret: boolean): void {
    const variable = this.draft()?.variables?.[index];
    if (!variable) return;
    // Turning a value into a secret moves it to the Keychain on save.
    this.updateVariable(index, { secret, secretChanged: secret && variable.value !== '', secretSet: false });
  }

  /** Makes every exposed password a secret, and saves at once. */
  protected async protect(): Promise<void> {
    for (const index of this.exposed()) this.setSecret(index, true);
    await this.save();
  }

  protected addVariable(): void {
    this.update({ variables: [...(this.draft()?.variables ?? []), { name: '', value: '', type: ValueType.ValueString, secret: false, disabled: false, description: '', secretSet: false, secretChanged: false }] });
  }

  protected removeVariable(index: number): void {
    this.update({ variables: (this.draft()?.variables ?? []).filter((_, position) => position !== index) });
  }

  protected nameProblem(name: string, index: number): string | undefined {
    if (!name) return 'A variable needs a name.';
    if (!NAME_PATTERN.test(name)) return 'Use letters, digits, "_", "-" and "." only.';
    if ((this.draft()?.variables ?? []).findIndex((variable) => variable.name === name) !== index) return 'This name appears twice.';
    return undefined;
  }

  protected async reveal(index: number): Promise<void> {
    const selection = this.selection();
    const variable = this.draft()?.variables?.[index];
    if (!selection || !variable) return;
    const value = await Environments.RevealSecret(selection.collectionIdentifier, selection.name, variable.name);
    this.updateVariable(index, { value });
    this.saved.update((saved) => (saved ? { ...saved, variables: (saved.variables ?? []).map((entry, position) => (position === index ? { ...entry, value } : entry)) } : saved));
    this.revealed.update((set) => new Set([...set, index]));
    setTimeout(() => {
      this.revealed.update((set) => {
        const next = new Set(set);
        next.delete(index);
        return next;
      });
    }, REVEAL_MILLISECONDS);
  }

  protected async save(): Promise<void> {
    const selection = this.selection();
    const draft = this.draft();
    if (!selection || !draft || this.problem()) return;
    try {
      await Environments.Save(selection.collectionIdentifier, selection.name, draft);
      await this.store.load();
      // A renamed environment stays the one in use.
      await this.show(this.store.active());
      this.toasts.show('The environment is saved.', 'success');
    } catch (error) {
      this.toasts.show(readFailure(error).message, 'error');
    }
  }

  protected async create(): Promise<void> {
    if (!(await this.mayLeave())) return;
    const name = await this.prompts.ask({ title: 'New environment', label: 'Name', value: '', confirmLabel: 'Create', placeholder: 'Staging' });
    if (!name) return;
    await this.make(IN_APP, name, () => Environments.Create(IN_APP, name));
  }

  protected async clone(): Promise<void> {
    const selection = this.selection();
    if (!selection || !(await this.mayLeave())) return;
    const name = await this.prompts.ask({ title: 'Clone the environment', label: 'Name of the copy', value: `${selection.name} copy`, confirmLabel: 'Clone' });
    if (!name) return;
    await this.make(selection.collectionIdentifier, name, () => Environments.Clone(selection.collectionIdentifier, selection.name, name));
  }

  /** Makes an environment, then uses and shows it. */
  private async make(collectionIdentifier: string, name: string, work: () => Promise<void>): Promise<void> {
    try {
      await work();
      await this.store.use({ collectionIdentifier, name: name.trim() });
      await this.show(this.store.active());
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected async remove(): Promise<void> {
    const selection = this.selection();
    if (!selection) return;
    if (!(await this.confirmation.ask({ title: `Delete ${selection.name}?`, message: 'The environment file and its secrets in the Keychain are deleted.', confirmLabel: 'Delete', tone: 'danger' }))) return;
    try {
      await Environments.Delete(selection.collectionIdentifier, selection.name);
      await this.store.load();
      await this.show(this.store.active());
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected async exportEnvironment(): Promise<void> {
    const selection = this.selection();
    if (!selection) return;
    const choice = await this.confirmation.choose({ title: 'Export with the secret values?', message: 'Without them, the secrets are exported empty and can be shared safely.', confirmLabel: 'Without secrets', alternativeLabel: 'With secrets', tone: 'primary' });
    if (choice === 'cancelled') return;
    try {
      const path = await Exporting.Environment(selection.collectionIdentifier, selection.name, choice === 'alternative');
      if (path) this.toasts.show(`Exported to ${path}`, 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  /** Imports the environment files among what was dropped. */
  protected async dropped(paths: string[]): Promise<void> {
    try {
      const found = (await Importing.Inspect(paths)) ?? [];
      const files = found.filter((item) => item.kind === 'environment').map((item) => item.path);
      if (files.length) {
        await this.importPaths(files);
        return;
      }
      const other = found[0];
      this.toasts.show(other?.kind === 'unsupported' ? other.message : `${other?.name ?? 'This'} holds requests, not environments. Drop it on the main window instead.`, 'warning');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected async importFiles(): Promise<void> {
    const files = (await ApplicationService.ChooseFiles('Choose environment files (Postman or Bruno JSON)')) ?? [];
    if (files.length) await this.importPaths(files);
  }

  private async importPaths(files: string[]): Promise<void> {
    if (!(await this.mayLeave())) return;
    let result = await Environments.Import(IN_APP, files, '');
    if ((result.conflicts ?? []).length) {
      const choice = await this.confirmation.choose({
        title: `${(result.conflicts ?? []).join(', ')} already exist`,
        message: 'Replace them, or keep both with a new name?',
        confirmLabel: 'Keep both',
        alternativeLabel: 'Replace',
        tone: 'primary',
      });
      if (choice === 'cancelled') return;
      result = await Environments.Import(IN_APP, files, choice === 'alternative' ? 'replace' : 'keep-both');
    }
    const imported = result.imported ?? [];
    if (imported.length) {
      await this.store.use({ collectionIdentifier: IN_APP, name: imported[0] });
      await this.show(this.store.active());
      this.toasts.show(`Imported ${imported.join(', ')}.${imported.length === 1 ? ' It is now in use.' : ''}`, 'success');
    }
    for (const problem of result.problems ?? []) this.toasts.show(problem, 'error');
  }

  protected async close(): Promise<void> {
    if (await this.mayLeave()) this.store.dialogOpen.set(false);
  }
}
