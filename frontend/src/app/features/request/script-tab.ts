import { Component, computed, inject, input, output, signal, viewChild } from '@angular/core';
import type { Request, Scripts } from '@backend/domain';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { CodeEditor } from '@shared/editor/code-editor';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { Icon } from '@shared/icon';
import { SCRIPT_SNIPPETS } from './script-snippets';

type Phase = 'beforeRequest' | 'afterResponse';

/** The scripts that run before the request and after the response. */
@Component({
  selector: 'app-script-tab',
  imports: [CodeEditor, SegmentedControl, Icon],
  template: `
    <div class="toolbar">
      <app-segmented-control [options]="phases" [value]="phase()" (valueChange)="phase.set($event)" />
      <span class="note"><app-icon name="shield" [size]="13" /> Runs in the sandbox</span>
      <span class="spacer"></span>
      <button class="button ghost small" type="button" (click)="snippets($event)">Snippets</button>
    </div>
    <app-code-editor #editor class="editor" language="javascript" [label]="phase() === 'beforeRequest' ? 'Pre-request script' : 'Post-response script'" [value]="code()" (valueChange)="setCode($event)" />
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
      gap: var(--space-5);
      margin-bottom: var(--space-4);
    }
    .note {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
    .editor {
      flex: 1;
      min-height: 160px;
      margin: 0 calc(var(--space-6) * -1);
    }
  `,
})
export class ScriptTab {
  readonly scripts = input.required<Scripts>();
  readonly scriptsChange = output<Scripts>();
  private readonly menus = inject(ContextMenuStore);
  private readonly editor = viewChild<CodeEditor>('editor');

  protected readonly phases: SegmentOption<Phase>[] = [
    { value: 'beforeRequest', label: 'Before the request' },
    { value: 'afterResponse', label: 'After the response' },
  ];
  protected readonly phase = signal<Phase>('beforeRequest');
  protected readonly code = computed(() => this.scripts()[this.phase()] ?? '');

  protected setCode(code: string): void {
    this.scriptsChange.emit({ ...this.scripts(), [this.phase()]: code });
  }

  protected snippets(event: MouseEvent): void {
    this.menus.openBelow(
      event,
      SCRIPT_SNIPPETS.map((snippet) => ({ label: snippet.label, run: () => this.editor()?.mounted()?.insertAtCursor(snippet.code) })),
    );
  }
}

/** The Script tab of a request. */
@Component({
  selector: 'app-request-script-tab',
  imports: [ScriptTab],
  template: `<app-script-tab [scripts]="request().scripts" (scriptsChange)="requestChange.emit({ ...request(), scripts: $event })" />`,
  styles: `
    :host {
      display: block;
      height: 100%;
    }
  `,
})
export class RequestScriptTab {
  readonly request = input.required<Request>();
  readonly requestChange = output<Request>();
}
