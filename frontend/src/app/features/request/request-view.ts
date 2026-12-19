import { Component, ElementRef, computed, inject, input, signal } from '@angular/core';
import { Service as Importing } from '@backend/features/importing';
import { Service as Collections } from '@backend/features/collections';
import { RequestType, type Request } from '@backend/domain';
import { TabsStore, type WorkspaceTab } from '@core/tabs/tabs-store';
import { SendStore } from '@core/sending/send-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { ToastStore } from '@core/notifications/toast-store';
import { applyURL, normalizeRequest } from '@core/requests/request-model';
import { ResizeHandle } from '@shared/resize-handle';
import { CodeEditor } from '@shared/editor/code-editor';
import { Icon } from '@shared/icon';
import { EmptyState } from '@shared/empty-state';
import { CollectionsStore } from '@core/collections/collections-store';
import { CollectionActions } from '../sidebar/collection-actions';
import { URLBar } from './url-bar';
import { RequestEditor } from './request-editor';
import { ResponsePane } from '../response/response-pane';

/**
 * A request tab: the URL bar, then the request and its response side by
 * side (or stacked), with a divider that can be dragged.
 */
@Component({
  selector: 'app-request-view',
  imports: [EmptyState, URLBar, RequestEditor, ResponsePane, ResizeHandle, CodeEditor, Icon],
  host: { '[class.stacked]': "panels.layout() === 'stacked'" },
  template: `
    @if (tab().problem && !tab().draft && missingCollection(); as missing) {
      <app-empty-state class="missing" icon="folderOpen" title="The collection folder is missing" description="It was moved, renamed or deleted outside Rivet.">
        <code>{{ missing.path }}</code>
        <div class="missing-actions">
          <button class="button primary" type="button" (click)="locate(missing.identifier)">Locate the folder…</button>
          <button class="button" type="button" (click)="actions.closeCollection(missing.identifier)">Remove from the sidebar</button>
        </div>
      </app-empty-state>
    } @else if (tab().problem && !tab().draft) {
      <div class="broken">
        <div class="banner danger"><app-icon name="warningCircle" [size]="16" /> {{ tab().problem }}</div>
        @if (!tab().deletedOnDisk) {
          <p class="muted">The file does not parse. Fix it here and save; the rest of the collection still works.</p>
          <app-code-editor class="raw framed" language="text" label="File" [value]="rawText()" (valueChange)="rawText.set($event)" />
          <div><button class="button primary" type="button" (click)="saveRaw()">Save the file</button></div>
        }
      </div>
    } @else if (tab().draft; as draft) {
      @if (unsupported()) {
        <div class="banner"><app-icon name="info" [size]="16" /> This request type ({{ draft.type }}) is not supported yet. It is shown read-only and left untouched on disk.</div>
      }
      @if (tab().conflict) {
        <div class="banner warning">
          <app-icon name="warning" [size]="16" /> {{ draft.name }} was changed on disk.
          <span class="spacer"></span>
          <button class="button small" type="button" (click)="tabs.keepMine(tab().identifier)">Keep mine</button>
          <button class="button small" type="button" (click)="tabs.reload(tab().identifier)">Load the new version</button>
        </div>
      } @else if (tab().deletedOnDisk) {
        <div class="banner warning"><app-icon name="warning" [size]="16" /> The file was deleted on disk. Save writes it again.</div>
      }
      <app-url-bar
        class="url-bar"
        [request]="draft"
        [sending]="sending()"
        [canSave]="tab().kind !== 'request' || tabs.isDirty(tab()) || !!tab().deletedOnDisk"
        (urlChange)="update(applyURL($any(draft), $event))"
        (methodChange)="update({ ...draft, method: $event })"
        (send)="sends.sendOrCancel(tab())"
        (save)="save()"
        (code)="panels.codeTarget.set({ tabIdentifier: tab().identifier })"
        [pasteHandler]="pasteHandler"
      />
      <div class="split" #split [style.--request-share]="panels.splitRatio()">
        <app-request-editor class="request" [tab]="tab()" [request]="draft" [lastBody]="lastBody()" (requestChange)="update($event)" />
        <app-resize-handle class="divider" [axis]="panels.layout() === 'side' ? 'horizontal' : 'vertical'" label="Resize the request and the response" (moved)="resize($event)" (reset)="panels.setSplitRatio(0.5)" />
        <app-response-pane class="response" [tab]="tab()" />
      </div>
    } @else {
      <p class="loading muted">Loading…</p>
    }
  `,
  styles: `
    .missing code {
      color: var(--color-text-muted);
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      user-select: text;
    }
    .missing-actions {
      display: flex;
      gap: var(--space-4);
    }
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      min-height: 0;
    }
    .url-bar {
      padding: var(--space-5) var(--space-5) var(--space-4);
      border-bottom: 1px solid var(--color-border);
    }
    .split {
      display: grid;
      grid-template-columns: calc(var(--request-share) * 100%) 0 minmax(0, 1fr);
      flex: 1;
      min-height: 0;
    }
    :host(.stacked) .split {
      grid-template-columns: minmax(0, 1fr);
      grid-template-rows: calc(var(--request-share) * 100%) 0 minmax(0, 1fr);
    }
    .request,
    .response {
      min-width: 0;
      min-height: 0;
    }
    .divider {
      position: relative;
      z-index: 2;
      border-left: 1px solid var(--color-border);
    }
    :host(.stacked) .divider {
      border-left: none;
      border-top: 1px solid var(--color-border);
    }
    .banner {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      margin: var(--space-4) var(--space-5) 0;
      padding: var(--space-3) var(--space-5);
      border-radius: var(--radius-md);
      background: var(--color-accent-soft);
      font-size: var(--text-sm);
    }
    .banner.warning {
      background: color-mix(in srgb, var(--color-warning) 14%, transparent);
    }
    .banner.danger {
      background: color-mix(in srgb, var(--color-danger) 12%, transparent);
    }
    .broken {
      display: flex;
      flex-direction: column;
      gap: var(--space-5);
      height: 100%;
      padding-bottom: var(--space-5);
    }
    .broken > p,
    .broken > div:last-child {
      margin: 0 var(--space-5);
    }
    .raw {
      flex: 1;
      margin: 0 var(--space-5);
      min-height: 0;
    }
    .loading {
      padding: var(--space-7);
    }
  `,
})
export class RequestView {
  readonly tab = input.required<WorkspaceTab>();

  protected readonly tabs = inject(TabsStore);
  protected readonly sends = inject(SendStore);
  protected readonly panels = inject(PanelsStore);
  private readonly toasts = inject(ToastStore);
  private readonly collections = inject(CollectionsStore);
  protected readonly actions = inject(CollectionActions);
  /** The tab's collection, when its folder is gone. */
  protected readonly missingCollection = computed(() => {
    const summary = this.collections.summary(this.tab().collectionIdentifier);
    return summary?.missing ? summary : undefined;
  });
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  protected readonly applyURL = applyURL;
  protected readonly rawText = signal('');

  protected readonly sending = computed(() => this.sends.state(this.tab().identifier).sending);
  protected readonly unsupported = computed(() => {
    const type = this.tab().draft?.type;
    return type === RequestType.RequestWebSocket || type === RequestType.RequestGRPC;
  });
  protected readonly lastBody = computed(() => {
    const result = this.sends.state(this.tab().identifier).result;
    return result?.response ? { status: result.response.status } : undefined;
  });

  constructor() {
    queueMicrotask(async () => {
      const tab = this.tab();
      if (tab.problem && !tab.draft && !tab.deletedOnDisk) {
        try {
          this.rawText.set(await Collections.ReadText(tab.collectionIdentifier, tab.relativePath));
        } catch {
          this.rawText.set('');
        }
      }
    });
  }

  /** Finds the folder again, then reads the tabs of the collection anew. */
  protected async locate(identifier: string): Promise<void> {
    await this.collections.locate(identifier);
    if (this.collections.summary(identifier)?.missing) return;
    for (const tab of this.tabs.tabs().filter((candidate) => candidate.kind === 'request' && candidate.collectionIdentifier === identifier && !candidate.draft)) {
      await this.tabs.reload(tab.identifier);
    }
  }

  protected update(request: Request): void {
    this.tabs.updateDraft(this.tab().identifier, () => request);
  }

  protected async save(): Promise<void> {
    if (this.tab().kind === 'request') {
      await this.tabs.save(this.tab().identifier);
    } else {
      this.panels.saveTarget.set({ tabIdentifier: this.tab().identifier });
    }
  }

  protected resize(delta: number): void {
    const split = this.host.nativeElement.querySelector<HTMLElement>('.split');
    if (!split) return;
    const size = this.panels.layout() === 'side' ? split.clientWidth : split.clientHeight;
    this.panels.setSplitRatio(this.panels.splitRatio() + delta / Math.max(1, size));
  }

  /** Pasting a cURL command replaces the request, with Undo. */
  protected readonly pasteHandler = (text: string): boolean => {
    if (!/^\s*curl\s/i.test(text)) return false;
    void this.replaceWithCurl(text.trim());
    return true;
  };

  private async replaceWithCurl(text: string): Promise<void> {
    const draft = this.tab().draft;
    if (!draft) return;
    try {
      const parsed = normalizeRequest(await Importing.ParseCurl(text));
      const previous = draft;
      this.update({ ...parsed, name: draft.name, relativePath: draft.relativePath, sequence: draft.sequence, docs: draft.docs, tags: draft.tags });
      this.toasts.show('The request was replaced by the cURL command.', 'information', { label: 'Undo', run: () => this.update(previous) });
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected async saveRaw(): Promise<void> {
    const tab = this.tab();
    try {
      await Collections.SaveText(tab.collectionIdentifier, tab.relativePath, this.rawText());
      this.toasts.show('Saved.', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
