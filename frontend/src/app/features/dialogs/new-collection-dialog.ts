import { Component, computed, inject, signal } from '@angular/core';
import { Service as General } from '@backend/features/general';
import { ApplicationService } from '@backend/app';
import { CollectionsStore } from '@core/collections/collections-store';
import { safeFolderName } from '@core/collections/folder-choices';
import { TabsStore } from '@core/tabs/tabs-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Autofocus } from '@shared/autofocus';
import { FileDrop } from '@shared/file-drop';

const LAST_PARENT_KEY = 'rivet.collections.last_parent';

/** Name and parent folder of a new collection, with the folder it creates. */
@Component({
  selector: 'app-new-collection-dialog',
  imports: [DialogFrame, Autofocus, FileDrop],
  template: `
    <app-dialog-frame title="New collection" (closed)="close()">
      <label class="field">
        <span class="field-label">Name</span>
        <input class="text-input" autofocus [value]="name()" (input)="name.set($any($event.target).value)" (keydown.enter)="create()" />
      </label>
      <label class="field drop-area" appFileDrop="new-collection-folder" (filesDropped)="dropped($event)">
        <span class="field-label">Parent folder (you can drop one here)</span>
        <span class="row">
          <input class="text-input" [value]="parent()" (input)="parent.set($any($event.target).value)" />
          <button class="button" type="button" (click)="choose()">Choose...</button>
        </span>
      </label>
      <p class="muted preview">Creates <span class="monospace">{{ folder() }}</span></p>
      <div dialog-footer>
        <button class="button" type="button" (click)="close()">Cancel</button>
        <button class="button primary" type="button" data-save [disabled]="!name().trim() || !parent() || busy()" (click)="create()">Create</button>
      </div>
    </app-dialog-frame>
  `,
  styles: `
    .field {
      margin-bottom: var(--space-5);
    }
    .row {
      display: flex;
      gap: var(--space-3);
    }
    .row input {
      flex: 1;
    }
    .preview {
      font-size: var(--text-sm);
      word-break: break-all;
    }
  `,
})
export class NewCollectionDialog {
  private readonly panels = inject(PanelsStore);
  private readonly collections = inject(CollectionsStore);
  private readonly tabs = inject(TabsStore);
  protected readonly name = signal('');
  protected readonly parent = signal('');
  protected readonly busy = signal(false);
  protected readonly folder = computed(() => `${this.parent().replace(/\/$/, '')}/${safeFolderName(this.name())}`);

  constructor() {
    const last = localStorage.getItem(LAST_PARENT_KEY);
    if (last) this.parent.set(last);
    else void General.Settings().then((settings) => this.parent.set(settings.defaultCollectionFolder));
  }

  protected async dropped(paths: string[]): Promise<void> {
    this.parent.set(await ApplicationService.FolderOf(paths[0]));
  }

  protected async choose(): Promise<void> {
    const folder = await ApplicationService.ChooseFolder('Choose the parent folder', this.parent());
    if (folder) this.parent.set(folder);
  }

  protected async create(): Promise<void> {
    if (!this.name().trim() || !this.parent() || this.busy()) return;
    this.busy.set(true);
    const summary = await this.collections.create(this.name().trim(), this.parent());
    this.busy.set(false);
    if (!summary) return;
    localStorage.setItem(LAST_PARENT_KEY, this.parent());
    this.tabs.openSettingsTab('collection', summary.identifier);
    this.close();
  }

  protected close(): void {
    this.panels.newCollectionOpen.set(false);
  }
}
