import { Component, computed, DestroyRef, ElementRef, afterNextRender, effect, inject, input, output, signal } from '@angular/core';
import { VariableSourceProvider } from '@core/environments/variable-source';
import { VariablesStore } from '@core/environments/variables-store';
import { EditorPreferencesStore } from '@core/settings/editor-preferences-store';
import type { GraphQLSchema } from 'graphql';
import type { EditorLanguage, MountedEditor } from './editor-setup';

/**
 * A code editor: line numbers, folding, search (Cmd+F), bracket matching
 * and syntax colours, with {{variables}} highlighted and completed.
 */
@Component({
  selector: 'app-code-editor',
  template: '',
  styles: `
    :host {
      display: block;
      min-height: 0;
      overflow: hidden;
    }
    :host(.framed) {
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-md);
      background: var(--color-field);
    }
    :host(.framed:focus-within) {
      border-color: var(--color-accent);
    }
  `,
})
export class CodeEditor {
  readonly value = input.required<string>();
  readonly language = input<EditorLanguage>('text');
  readonly label = input('Code');
  readonly readOnly = input(false);
  /** Not given: the editor preference. */
  readonly wrap = input<boolean | undefined>(undefined);
  readonly lineNumbers = input<boolean | undefined>(undefined);
  readonly placeholder = input('');
  /** Whether {{variables}} are highlighted and completed. */
  readonly variables = input(true);
  /** The GraphQL schema, for completion and validation. */
  readonly schema = input<GraphQLSchema | undefined>(undefined);
  readonly valueChange = output<string>();

  private readonly editor = signal<MountedEditor | undefined>(undefined);
  private readonly source = inject(VariableSourceProvider).source;
  private readonly variablesStore = inject(VariablesStore);
  private readonly preferences = inject(EditorPreferencesStore).preferences;
  private readonly effectiveWrap = computed(() => this.wrap() ?? this.preferences().wrap);

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef);
    const destroyRef = inject(DestroyRef);
    afterNextRender(async () => {
      const { mountEditor } = await import('./editor-setup');
      if (destroyRef.destroyed) return;
      this.editor.set(
        mountEditor(host.nativeElement, {
          value: this.value(),
          language: this.language(),
          label: this.label(),
          readOnly: this.readOnly(),
          singleLine: false,
          wrap: this.effectiveWrap(),
          lineNumbers: this.lineNumbers() ?? this.preferences().lineNumbers,
          tabSize: this.preferences().tabSize,
          closeBrackets: this.preferences().closeBrackets,
          placeholder: this.placeholder(),
          variables: this.variables() ? this.source : undefined,
          changed: (value) => this.valueChange.emit(value),
        }),
      );
    });
    effect(() => this.editor()?.setValue(this.value()));
    effect(() => this.editor()?.setLanguage(this.language()));
    effect(() => this.editor()?.setReadOnly(this.readOnly()));
    effect(() => this.editor()?.setWrap(this.effectiveWrap()));
    effect(() => this.editor()?.setSchema(this.schema()));
    effect(() => {
      this.variablesStore.known();
      this.editor()?.refreshVariables();
    });
    destroyRef.onDestroy(() => this.editor()?.destroy());
  }

  /** The editor, for search and scrolling. */
  mounted(): MountedEditor | undefined {
    return this.editor();
  }
}
