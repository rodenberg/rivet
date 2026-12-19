import { Component, ElementRef, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { AuthMode, BodyType, ParameterKind, RequestType, type Request } from '@backend/domain';
import { PanelsStore } from '@core/workspace/panels-store';
import { TabsStore, type WorkspaceTab } from '@core/tabs/tabs-store';
import { TabStrip, type TabDefinition } from '@shared/tab-strip';
import { IconButton } from '@shared/icon-button';
import { Popover } from '@shared/popover';
import { DocsEditor } from '@shared/docs-editor';
import { ParamsTab } from './params-tab';
import { BodyTab } from './body-tab';
import { HeadersTab } from './headers-tab';
import { AuthForm } from './auth-form';
import { VarsTab } from './vars-tab';
import { RequestScriptTab } from './script-tab';
import { RequestTestsTab } from './tests-tab';
import { RequestSettingsPanel } from './request-settings';

/** The tabs of a request, in order (Option+1 to Option+8). */
export const REQUEST_TABS = ['params', 'body', 'headers', 'auth', 'vars', 'script', 'tests', 'docs'];

/** The request side: a tab row, then the tab's editor. */
@Component({
  selector: 'app-request-editor',
  imports: [TabStrip, IconButton, Popover, ParamsTab, BodyTab, HeadersTab, AuthForm, VarsTab, RequestScriptTab, RequestTestsTab, RequestSettingsPanel, DocsEditor],
  template: `
    <app-tab-strip [tabs]="definitions()" [selected]="selected()" (selectedChange)="select($event)">
      <app-icon-button #settingsButton icon="sliders" label="Request settings" [active]="settingsOpen()" (pressed)="settingsOpen.set(!settingsOpen())" />
    </app-tab-strip>
    @if (settingsOpen()) {
      <app-popover title="Request settings" [width]="360" align="right" [anchor]="settingsAnchor()" (closed)="settingsOpen.set(false)">
        <app-request-settings [request]="request()" (requestChange)="requestChange.emit($event)" />
      </app-popover>
    }
    <div class="content">
      @switch (selected()) {
        @case ('params') {
          <app-params-tab [request]="request()" (requestChange)="requestChange.emit($event)" />
        }
        @case ('body') {
          <app-body-tab [request]="request()" [collectionIdentifier]="collection()" [relativePath]="path()" (requestChange)="requestChange.emit($event)" />
        }
        @case ('headers') {
          <app-headers-tab [request]="request()" [collectionIdentifier]="collection()" [relativePath]="path()" (requestChange)="requestChange.emit($event)" />
        }
        @case ('auth') {
          <app-auth-form [auth]="request().auth" [collectionIdentifier]="collection()" [relativePath]="path()" [inheritable]="!!collection()" (authChange)="requestChange.emit({ ...request(), auth: $event })" />
        }
        @case ('vars') {
          <app-vars-tab [request]="request()" (requestChange)="requestChange.emit($event)" />
        }
        @case ('script') {
          <app-request-script-tab [request]="request()" (requestChange)="requestChange.emit($event)" />
        }
        @case ('tests') {
          <app-request-tests-tab [request]="request()" [lastBody]="lastBody()" (requestChange)="requestChange.emit($event)" />
        }
        @case ('docs') {
          <app-docs-editor [value]="request().docs" (valueChange)="requestChange.emit({ ...request(), docs: $event })" />
        }
      }
    </div>
  `,
  styles: `
    :host {
      position: relative;
      display: flex;
      flex-direction: column;
      min-width: 0;
      min-height: 0;
    }
    app-popover {
      top: 40px;
      right: var(--space-4);
    }
    .content {
      flex: 1;
      min-height: 0;
      padding: var(--space-5) var(--space-6);
      overflow: auto;
    }
    .content:has(app-body-tab, app-request-script-tab, app-request-tests-tab, app-docs-editor) {
      display: flex;
      flex-direction: column;
    }
    .content > * {
      flex: 1;
      min-height: 0;
    }
  `,
})
export class RequestEditor {
  readonly tab = input.required<WorkspaceTab>();
  readonly request = input.required<Request>();
  readonly lastBody = input<unknown>(undefined);
  readonly requestChange = output<Request>();

  private readonly panels = inject(PanelsStore);
  private readonly tabs = inject(TabsStore);
  protected readonly settingsOpen = signal(false);
  private readonly settingsButton = viewChild('settingsButton', { read: ElementRef });
  protected readonly settingsAnchor = computed(() => this.settingsButton()?.nativeElement as HTMLElement | undefined);

  protected readonly collection = computed(() => (this.tab().kind === 'request' ? this.tab().collectionIdentifier : ''));
  protected readonly path = computed(() => (this.tab().kind === 'request' ? this.tab().relativePath : ''));
  protected readonly selected = computed(() => {
    const visible = this.definitions().map((definition) => definition.identifier);
    const wanted = this.tab().viewState.requestTab ?? (this.request().type === RequestType.RequestGraphQL ? 'body' : 'params');
    return visible.includes(wanted) ? wanted : visible[0];
  });

  protected readonly definitions = computed<TabDefinition[]>(() => {
    const request = this.request();
    const parameters = (request.parameters ?? []).filter((row) => !row.disabled && (row.name || row.kind === ParameterKind.ParameterPath)).length;
    const headers = (request.headers ?? []).filter((row) => !row.disabled && row.name).length;
    const variables = (request.variables.beforeRequest ?? []).length + (request.variables.fromResponse ?? []).length;
    const tests = (request.assertions ?? []).filter((row) => !row.disabled).length + (request.scripts.tests.match(/\btest\s*\(/g)?.length ?? 0);
    const graphQL = request.type === RequestType.RequestGraphQL;
    const all: TabDefinition[] = [
      { identifier: 'params', label: 'Params', count: parameters || undefined },
      { identifier: 'body', label: graphQL ? 'Query' : 'Body', dot: graphQL ? !!request.body.query.trim() : request.body.type !== BodyType.BodyNone },
      { identifier: 'headers', label: 'Headers', count: headers || undefined },
      { identifier: 'auth', label: 'Auth', dot: request.auth.mode !== AuthMode.AuthInherit },
      { identifier: 'vars', label: 'Vars', count: variables || undefined },
      { identifier: 'script', label: 'Script', dot: !!(request.scripts.beforeRequest.trim() || request.scripts.afterResponse.trim()) },
      { identifier: 'tests', label: 'Tests', count: tests || undefined },
      { identifier: 'docs', label: 'Docs', dot: !!request.docs.trim() },
    ];
    const hidden = this.panels.hiddenRequestTabs();
    return all.filter((definition) => !hidden.includes(definition.identifier));
  });

  constructor() {
    effect(() => {
      const request = this.panels.requestTabRequest();
      if (request) untracked(() => this.select(request.tab));
    });
  }

  protected select(identifier: string): void {
    this.tabs.setViewState(this.tab().identifier, { requestTab: identifier });
  }
}
