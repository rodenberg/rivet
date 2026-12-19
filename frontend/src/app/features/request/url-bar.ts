import { Component, computed, inject, input, output } from '@angular/core';
import type { Request } from '@backend/domain';
import { RequestType } from '@backend/domain';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { TextPromptStore } from '@core/dialogs/text-prompt-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { METHODS, methodColor, methodLabel } from '@core/requests/request-model';
import { VariableField } from '@shared/editor/variable-field';
import { IconButton } from '@shared/icon-button';
import { Icon } from '@shared/icon';

/**
 * The method, the URL with its variables and path parameters, and Send,
 * Save and Code. Pasting a cURL command is handled by the request view.
 */
@Component({
  selector: 'app-url-bar',
  imports: [VariableField, IconButton, Icon],
  template: `
    <div class="url-field">
      <button class="method" type="button" [style.color]="color()" (click)="chooseMethod($event)" [disabled]="graphQL()" [attr.aria-label]="'Method ' + request().method">
        {{ label() }}
        @if (!graphQL()) {
          <app-icon name="chevronDown" [size]="12" />
        }
      </button>
      <app-variable-field
        class="url"
        bare
        label="URL"
        [pathParameters]="true"
        [value]="request().url"
        [focusRequest]="panels.urlFocusRequest()"
        placeholder="Type a URL or paste a cURL command"
        (valueChange)="urlChange.emit($event)"
        (submitted)="send.emit()"
        [pasteHandler]="pasteHandler()"
      />
    </div>
    <button class="button primary send" type="button" (click)="send.emit()" [disabled]="!sending() && !request().url.trim()">
      {{ sending() ? 'Cancel' : 'Send' }}
    </button>
    <app-icon-button icon="save" label="Save (Cmd+S)" [disabled]="!canSave()" (pressed)="save.emit()" class="framed" />
    <app-icon-button icon="code" label="Generate code" (pressed)="code.emit()" class="framed" />
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      gap: var(--space-4);
    }
    .url-field {
      display: flex;
      flex: 1;
      align-items: center;
      min-width: 0;
      height: 36px;
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-md);
      background: var(--color-field);
    }
    .url-field:focus-within {
      border-color: var(--color-accent);
      box-shadow: 0 0 0 3px var(--color-accent-soft);
    }
    .method {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      height: 100%;
      min-width: 86px;
      padding: 0 var(--space-4);
      border: none;
      border-right: 1px solid var(--color-border);
      background: none;
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      font-weight: 700;
      cursor: pointer;
    }
    .method:disabled {
      cursor: default;
    }
    .url {
      flex: 1;
      font-size: var(--text-md);
    }
    .url:focus-within {
      box-shadow: none !important;
      border-color: transparent !important;
    }
    .send {
      height: 36px;
      min-width: 86px;
    }
    .framed {
      width: 36px;
      height: 36px;
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-md);
    }
  `,
})
export class URLBar {
  readonly request = input.required<Request>();
  readonly sending = input(false);
  readonly canSave = input(true);
  readonly urlChange = output<string>();
  readonly methodChange = output<string>();
  readonly send = output<void>();
  readonly save = output<void>();
  readonly code = output<void>();
  readonly pasteHandler = input<((text: string) => boolean) | undefined>(undefined);

  protected readonly panels = inject(PanelsStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly prompts = inject(TextPromptStore);

  protected readonly graphQL = computed(() => this.request().type === RequestType.RequestGraphQL);
  protected readonly label = computed(() => methodLabel(this.request().method, this.request().type));
  protected readonly color = computed(() => methodColor(this.request().method, this.request().type));

  protected chooseMethod(event: MouseEvent): void {
    this.menus.openBelow(event, [
      ...METHODS.map((method) => ({ label: method, run: () => this.methodChange.emit(method) })),
      { group: 'Other' },
      { label: 'Another method…', icon: 'edit' as const, run: () => void this.customMethod() },
    ]);
  }

  private async customMethod(): Promise<void> {
    const method = await this.prompts.ask({
      title: 'Another method',
      label: 'Method, for example PROPFIND or PURGE',
      value: '',
      confirmLabel: 'Use it',
      monospace: true,
      validate: (value) => (/^[A-Za-z-]*$/.test(value.trim()) ? undefined : 'A method has letters only.'),
    });
    if (method) this.methodChange.emit(method.toUpperCase());
  }
}
