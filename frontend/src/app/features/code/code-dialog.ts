import { readFailure } from '@core/runtime/failure';
import { Component, computed, effect, inject, signal } from '@angular/core';
import { Service as Sending } from '@backend/features/sending';
import type { ResolvedRequest } from '@backend/domain';
import { PanelsStore } from '@core/workspace/panels-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { ToastStore } from '@core/notifications/toast-store';
import { DialogFrame } from '@shared/dialog-frame';
import { CodeEditor } from '@shared/editor/code-editor';
import { copyText } from '@shared/clipboard';
import { CODE_TARGETS, generateCode } from './code-targets';

const TARGET_KEY = 'rivet.code.target';
const FILL_KEY = 'rivet.code.fill_variables';

/** "Generate code": the request in a language, with variables filled or not. */
@Component({
  selector: 'app-code-dialog',
  imports: [DialogFrame, CodeEditor],
  host: { '(document:keydown)': 'copyShortcut($event)' },
  template: `
    <app-dialog-frame title="Generate code" [width]="860" (closed)="panels.codeTarget.set(undefined)">
      <div class="layout">
        <nav class="targets">
          @for (target of targets; track target.key) {
            <button type="button" [class.selected]="target.key === targetKey()" (click)="choose(target.key)">{{ target.label }}</button>
          }
        </nav>
        <div class="main">
          <div class="options">
            <label class="check-row"><input type="checkbox" class="switch" [checked]="fill()" (change)="setFill($any($event.target).checked)" /> <span>Fill in the variables</span></label>
            <label class="check-row"><input type="checkbox" class="switch" [checked]="secrets()" [disabled]="!fill()" (change)="secrets.set($any($event.target).checked)" /> <span>Show secret values</span></label>
            @if (targetKey() === 'curl') {
              <label class="check-row"><input type="checkbox" class="switch" [checked]="longOptions()" (change)="longOptions.set($any($event.target).checked)" /> <span>Long options</span></label>
            }
          </div>
          @if (problem()) {
            <p class="field-error">{{ problem() }}</p>
          }
          <app-code-editor class="code framed" [value]="code()" [language]="language()" label="Code" [readOnly]="true" [variables]="false" [wrap]="true" />
        </div>
      </div>
      <div dialog-footer>
        <button class="button" type="button" (click)="panels.codeTarget.set(undefined)">Close</button>
        <button class="button primary" type="button" data-save (click)="copy()">Copy</button>
      </div>
    </app-dialog-frame>
  `,
  styles: `
    .layout {
      display: grid;
      grid-template-columns: 200px minmax(0, 1fr);
      gap: var(--space-6);
      height: 460px;
    }
    .targets {
      display: flex;
      flex-direction: column;
      overflow: auto;
    }
    .targets button {
      padding: var(--space-3) var(--space-4);
      border: none;
      border-radius: var(--radius-sm);
      background: none;
      color: var(--color-text);
      font-size: var(--text-sm);
      text-align: left;
      cursor: pointer;
    }
    .targets button:hover {
      background: var(--color-hover);
    }
    .targets button.selected {
      background: var(--color-accent-soft);
      color: var(--color-text-strong);
      font-weight: 600;
    }
    .main {
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
      min-height: 0;
    }
    .options {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-6);
    }
    .options .check-row {
      justify-content: flex-start;
      gap: var(--space-3);
      font-size: var(--text-sm);
    }
    .code {
      flex: 1;
      min-height: 0;
    }
  `,
})
export class CodeDialog {
  protected readonly panels = inject(PanelsStore);
  private readonly tabs = inject(TabsStore);
  private readonly toasts = inject(ToastStore);
  protected readonly targets = CODE_TARGETS;
  protected readonly targetKey = signal(localStorage.getItem(TARGET_KEY) ?? 'curl');
  protected readonly fill = signal(localStorage.getItem(FILL_KEY) !== 'false');
  protected readonly secrets = signal(false);
  protected readonly longOptions = signal(false);
  protected readonly code = signal('');
  protected readonly problem = signal('');
  private readonly resolved = signal<ResolvedRequest | undefined>(undefined);
  protected readonly language = computed(() => CODE_TARGETS.find((target) => target.key === this.targetKey())?.language ?? 'text');

  constructor() {
    effect(() => {
      const tab = this.tabs.find(this.panels.codeTarget()?.tabIdentifier ?? '');
      const options = { fillVariables: this.fill(), showSecrets: this.fill() && this.secrets() };
      if (!tab?.draft) return;
      const input = { tabIdentifier: tab.identifier, collectionIdentifier: tab.kind === 'request' ? tab.collectionIdentifier : '', relativePath: tab.kind === 'request' ? tab.relativePath : '', request: tab.draft };
      void Sending.Resolved(input, options).then(
        (resolved) => {
          this.problem.set('');
          this.resolved.set(resolved);
        },
        (error) => this.problem.set(readFailure(error).message),
      );
    });
    effect(() => {
      const resolved = this.resolved();
      const target = CODE_TARGETS.find((candidate) => candidate.key === this.targetKey()) ?? CODE_TARGETS[0];
      const long = this.longOptions();
      if (!resolved) return;
      void generateCode(resolved, target, long).then(
        (code) => this.code.set(code),
        (error) => this.code.set(`// This target could not make code for the request: ${readFailure(error).message}`),
      );
    });
  }

  protected choose(key: string): void {
    this.targetKey.set(key);
    localStorage.setItem(TARGET_KEY, key);
  }

  protected setFill(fill: boolean): void {
    this.fill.set(fill);
    localStorage.setItem(FILL_KEY, String(fill));
  }

  protected async copy(): Promise<void> {
    await copyText(this.code());
    this.toasts.show('The code is copied.', 'success');
    this.panels.codeTarget.set(undefined);
  }

  protected copyShortcut(event: KeyboardEvent): void {
    const selection = window.getSelection()?.toString() ?? '';
    if ((event.metaKey || event.ctrlKey) && event.key === 'c' && !selection) {
      event.preventDefault();
      void this.copy();
    }
  }
}
