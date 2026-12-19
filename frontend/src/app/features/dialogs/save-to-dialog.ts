import { Component, computed, inject, linkedSignal, signal } from '@angular/core';
import { CollectionsStore } from '@core/collections/collections-store';
import { folderChoices } from '@core/collections/folder-choices';
import { TabsStore } from '@core/tabs/tabs-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Autofocus } from '@shared/autofocus';

/** Saves a scratch or history request into a collection. */
@Component({
  selector: 'app-save-to-dialog',
  imports: [DialogFrame, Autofocus],
  template: `
    <app-dialog-frame title="Save to a collection" (closed)="close()">
      <label class="field">
        <span class="field-label">Name</span>
        <input class="text-input" autofocus [value]="name()" (input)="name.set($any($event.target).value)" (keydown.enter)="save()" />
      </label>
      <label class="field">
        <span class="field-label">Collection</span>
        <select class="text-input" (change)="collection.set($any($event.target).value)">
          @for (summary of writable(); track summary.identifier) {
            <option [value]="summary.identifier" [selected]="summary.identifier === collection()">{{ summary.name }}</option>
          }
        </select>
      </label>
      <label class="field">
        <span class="field-label">Folder</span>
        <select class="text-input" (change)="folder.set($any($event.target).value)">
          @for (choice of folders(); track choice.path) {
            <option [value]="choice.path" [selected]="choice.path === folder()">{{ choice.label }}</option>
          }
        </select>
      </label>
      @if (!writable().length) {
        <p class="muted">Create or open a collection first.</p>
      }
      <div dialog-footer>
        <button class="button" type="button" (click)="close()">Cancel</button>
        <button class="button primary" type="button" data-save [disabled]="!collection() || !name().trim() || busy()" (click)="save()">Save</button>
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
  `,
})
export class SaveToDialog {
  private readonly panels = inject(PanelsStore);
  private readonly collections = inject(CollectionsStore);
  private readonly tabs = inject(TabsStore);
  protected readonly writable = computed(() => this.collections.collections().filter((summary) => !summary.missing && !summary.readOnly));
  protected readonly name = linkedSignal(() => {
    const target = this.panels.saveTarget();
    const tab = target ? this.tabs.find(target.tabIdentifier) : undefined;
    return tab?.draft?.name || 'Untitled';
  });
  protected readonly collection = linkedSignal(() => this.writable()[0]?.identifier ?? '');
  protected readonly folder = linkedSignal(() => {
    this.collection();
    return '';
  });
  protected readonly folders = computed(() => folderChoices(this.collections.trees()[this.collection()]));
  protected readonly busy = signal(false);

  protected async save(): Promise<void> {
    const target = this.panels.saveTarget();
    if (!target || !this.collection() || !this.name().trim() || this.busy()) return;
    this.busy.set(true);
    const saved = await this.tabs.saveTo(target.tabIdentifier, this.collection(), this.folder(), this.name().trim());
    this.busy.set(false);
    if (saved) this.close();
  }

  protected close(): void {
    this.panels.saveTarget.set(undefined);
  }
}
