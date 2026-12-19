import { Component, computed, inject, linkedSignal, signal } from '@angular/core';
import { RequestType } from '@backend/domain';
import { Service as Importing } from '@backend/features/importing';
import { CollectionsStore } from '@core/collections/collections-store';
import { folderChoices } from '@core/collections/folder-choices';
import { applyURL, emptyRequest, METHODS, normalizeRequest } from '@core/requests/request-model';
import { TabsStore } from '@core/tabs/tabs-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { ToastStore } from '@core/notifications/toast-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Autofocus } from '@shared/autofocus';
import { SegmentedControl } from '@shared/segmented-control';

/** Name, type, method and URL (or a cURL command) of a new request. */
@Component({
  selector: 'app-new-request-dialog',
  imports: [DialogFrame, Autofocus, SegmentedControl],
  template: `
    <app-dialog-frame title="New request" [width]="560" (closed)="close()">
      <label class="field">
        <span class="field-label">Name</span>
        <input class="text-input" autofocus [value]="name()" (input)="name.set($any($event.target).value)" (keydown.enter)="create()" />
      </label>
      <div class="field">
        <span class="field-label">Type</span>
        <app-segmented-control [options]="types" [value]="type()" (valueChange)="type.set($any($event))" />
      </div>
      <label class="field">
        <span class="field-label">{{ type() === graphql ? 'Endpoint' : 'Method and URL, or a cURL command' }}</span>
        <span class="row">
          @if (type() !== graphql && !isCurl()) {
            <select class="text-input method" [value]="method()" (change)="method.set($any($event.target).value)">
              @for (option of methods; track option) {
                <option [value]="option" [selected]="option === method()">{{ option }}</option>
              }
            </select>
          }
          <input class="text-input monospace" placeholder="https://api.example.com/orders" [value]="url()" (input)="url.set($any($event.target).value)" (keydown.enter)="create()" />
        </span>
      </label>
      <div class="split">
        <label class="field">
          <span class="field-label">Collection</span>
          <select class="text-input" [value]="collection()" (change)="collection.set($any($event.target).value)">
            @for (summary of collections.collections(); track summary.identifier) {
              @if (!summary.missing && !summary.readOnly) {
                <option [value]="summary.identifier" [selected]="summary.identifier === collection()">{{ summary.name }}</option>
              }
            }
          </select>
        </label>
        <label class="field">
          <span class="field-label">Folder</span>
          <select class="text-input" [value]="folder()" (change)="folder.set($any($event.target).value)">
            @for (choice of folders(); track choice.path) {
              <option [value]="choice.path" [selected]="choice.path === folder()">{{ choice.label }}</option>
            }
          </select>
        </label>
      </div>
      <div dialog-footer>
        <button class="button" type="button" (click)="close()">Cancel</button>
        <button class="button primary" type="button" data-save [disabled]="!collection() || busy()" (click)="create()">Create</button>
      </div>
    </app-dialog-frame>
  `,
  styles: `
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      margin-bottom: var(--space-5);
    }
    .row {
      display: flex;
      gap: var(--space-3);
    }
    .row input {
      flex: 1;
    }
    .method {
      width: 110px;
    }
    .split {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: var(--space-5);
    }
  `,
})
export class NewRequestDialog {
  private readonly panels = inject(PanelsStore);
  protected readonly collections = inject(CollectionsStore);
  private readonly tabs = inject(TabsStore);
  private readonly toasts = inject(ToastStore);
  protected readonly graphql = RequestType.RequestGraphQL;
  protected readonly methods = METHODS;
  protected readonly types = [
    { value: RequestType.RequestHTTP, label: 'HTTP' },
    { value: RequestType.RequestGraphQL, label: 'GraphQL' },
  ];
  protected readonly name = signal('Untitled');
  protected readonly type = signal<RequestType>(RequestType.RequestHTTP);
  protected readonly method = signal('GET');
  protected readonly url = signal('');
  protected readonly busy = signal(false);
  protected readonly collection = linkedSignal(() => this.panels.newRequestTarget()?.collectionIdentifier || this.collections.collections().find((summary) => !summary.missing)?.identifier || '');
  protected readonly folder = linkedSignal(() => {
    const target = this.panels.newRequestTarget();
    return target && target.collectionIdentifier === this.collection() ? target.folderPath : '';
  });
  protected readonly folders = computed(() => folderChoices(this.collections.trees()[this.collection()]));
  protected readonly isCurl = computed(() => /^\s*curl\s/i.test(this.url()));

  protected async create(): Promise<void> {
    if (!this.collection() || this.busy()) return;
    this.busy.set(true);
    try {
      let request = emptyRequest(this.name().trim() || 'Untitled', this.type());
      if (this.isCurl()) {
        request = { ...normalizeRequest(await Importing.ParseCurl(this.url())), name: request.name };
      } else {
        request = applyURL({ ...request, method: this.type() === this.graphql ? 'POST' : this.method() }, this.url().trim());
      }
      const path = await this.collections.createRequest(this.collection(), this.folder(), request);
      if (path) {
        await this.tabs.openRequest(this.collection(), path, { preview: false });
        this.close();
      }
    } catch (error) {
      this.toasts.showFailure(error);
    } finally {
      this.busy.set(false);
    }
  }

  protected close(): void {
    this.panels.newRequestTarget.set(undefined);
  }
}
