import {
  booleanAttribute, Component, DestroyRef, ElementRef, afterNextRender, effect, inject, input, output, signal } from '@angular/core';
import { VariableSourceProvider } from '@core/environments/variable-source';
import { VariablesStore } from '@core/environments/variables-store';
import type { MountedEditor } from './editor-setup';

/**
 * A single-line field that takes {{variables}}: they show as chips, blue
 * when they have a value and red when not, with a card on hover and
 * completion after "{{".
 */

/** How long a focus request still applies to a field that mounts. */
const FOCUS_REQUEST_LIFETIME_MILLISECONDS = 1000;
@Component({
  selector: 'app-variable-field',
  template: '',
  host: {
    '[class.masked]': 'masked()',
    '[class.bare]': 'bare()',
  },
  styles: `
    :host {
      display: block;
      min-width: 0;
      padding: 5px var(--space-4);
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-md);
      background: var(--color-field);
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      line-height: 18px;
      overflow: hidden;
      cursor: text;
    }
    :host(:focus-within) {
      border-color: var(--color-accent);
      box-shadow: 0 0 0 3px var(--color-accent-soft);
    }
    :host(.bare) {
      padding: 4px var(--space-3);
      border-color: transparent;
      background: transparent;
      box-shadow: none;
    }
    :host(.bare:hover) {
      background: var(--color-hover);
    }
    :host(.bare:focus-within) {
      border-color: var(--color-accent);
      background: var(--color-field);
    }
    :host(.masked) ::ng-deep .cm-line {
      -webkit-text-security: disc;
    }
    :host ::ng-deep .cm-editor {
      height: auto;
    }
  `,
})
export class VariableField {
  readonly value = input.required<string>();
  readonly label = input('Value');
  readonly placeholder = input('');
  readonly masked = input(false);
  readonly bare = input(false, { transform: booleanAttribute });
  readonly readOnly = input(false);
  readonly pathParameters = input(false);
  readonly focusRequest = input(0);
  readonly pasteHandler = input<((text: string) => boolean) | undefined>(undefined);
  readonly valueChange = output<string>();
  readonly submitted = output<void>();
  readonly focusChanged = output<boolean>();

  private readonly editor = signal<MountedEditor | undefined>(undefined);
  private readonly source = inject(VariableSourceProvider).source;
  private readonly variablesStore = inject(VariablesStore);

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef);
    const destroyRef = inject(DestroyRef);
    afterNextRender(async () => {
      const { mountEditor } = await import('./editor-setup');
      if (destroyRef.destroyed) return;
      this.editor.set(
        mountEditor(host.nativeElement, {
          value: this.value(),
          language: 'text',
          label: this.label(),
          readOnly: this.readOnly(),
          singleLine: true,
          wrap: false,
          lineNumbers: false,
          placeholder: this.placeholder(),
          variables: this.source,
          pathParameters: this.pathParameters(),
          changed: (value) => this.valueChange.emit(value),
          submitted: () => this.submitted.emit(),
          pasteHandler: (text) => this.pasteHandler()?.(text) ?? false,
          focusChanged: (focused) => this.focusChanged.emit(focused),
        }),
      );
    });
    effect(() => this.editor()?.setValue(this.value()));
    effect(() => this.editor()?.setReadOnly(this.readOnly()));
    effect(() => {
      this.variablesStore.known();
      this.editor()?.refreshVariables();
    });
    effect(() => {
      // A request is a timestamp: a field that mounts just after one (a new
      // tab) takes the focus, one that mounts later does not.
      const requestedAt = this.focusRequest();
      if (requestedAt > 0 && Date.now() - requestedAt < FOCUS_REQUEST_LIFETIME_MILLISECONDS) this.editor()?.focus();
    });
    destroyRef.onDestroy(() => this.editor()?.destroy());
  }
}
