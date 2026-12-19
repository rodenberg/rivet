import { Component } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { Service as General, type Settings } from '@backend/features/general';
import { FileDrop } from '@shared/file-drop';
import { NumberField } from './number-field';
import { SettingsDraft } from './settings-draft';

const DEFAULTS: Settings = {
  restoreTabs: true,
  previewTabs: true,
  confirmCloseUnsaved: true,
  autoSave: false,
  autoSaveDelayMs: 1000,
  defaultCollectionFolder: '',
  language: 'en',
  systemNotifications: true,
  longRequestSeconds: 10,
};

/** Tabs, saving and the folder offered for new collections. */
@Component({
  selector: 'app-general-settings',
  imports: [NumberField, FileDrop],
  template: `
    <section>
      <h3 class="card-title">Tabs</h3>
      <div class="card">
        <label class="row">
          <span class="row-text"><span class="row-label">Start with the last tabs</span><span class="row-hint">The tabs and their unsaved edits come back when Rivet starts</span></span>
          <input type="checkbox" class="switch" [checked]="values().restoreTabs" (change)="draft.change({ restoreTabs: $any($event.target).checked })" />
        </label>
        <label class="row">
          <span class="row-text"><span class="row-label">Preview tabs</span><span class="row-hint">A single click opens a request in a tab that the next click replaces; a double click keeps it</span></span>
          <input type="checkbox" class="switch" [checked]="values().previewTabs" (change)="draft.change({ previewTabs: $any($event.target).checked })" />
        </label>
        <label class="row">
          <span class="row-text"><span class="row-label">Confirm before closing unsaved tabs</span></span>
          <input type="checkbox" class="switch" [checked]="values().confirmCloseUnsaved" (change)="draft.change({ confirmCloseUnsaved: $any($event.target).checked })" />
        </label>
        <label class="row">
          <span class="row-text"><span class="row-label">Save automatically</span><span class="row-hint">Writes a request file shortly after each edit</span></span>
          <input type="checkbox" class="switch" [checked]="values().autoSave" (change)="draft.change({ autoSave: $any($event.target).checked })" />
        </label>
        @if (values().autoSave) {
          <div class="row">
            <span class="row-text"><span class="row-label">After</span></span>
            <app-number-field [value]="values().autoSaveDelayMs" [minimum]="200" [maximum]="60000" [step]="100" unit="ms" label="Save delay" (changed)="draft.change({ autoSaveDelayMs: $event })" />
          </div>
        }
      </div>
    </section>
    <section>
      <h3 class="card-title">Collections</h3>
      <div class="card">
        <div class="row stacked drop-area" appFileDrop="settings-folder" (filesDropped)="dropped($event)">
          <span class="row-text"><span class="row-label">Folder for new collections</span><span class="row-hint">Offered as the parent folder of a new collection. You can drop a folder here</span></span>
          <span class="path">
            <input class="text-input monospace" [value]="values().defaultCollectionFolder" (change)="draft.change({ defaultCollectionFolder: $any($event.target).value })" />
            <button type="button" class="button small" (click)="choose()">Choose</button>
          </span>
        </div>
      </div>
    </section>
    <p class="muted note">Changes apply when the next tab opens; restart Rivet for the tab settings to take full effect.</p>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
  styles: `
    .path {
      display: flex;
      gap: var(--space-3);
    }
    .path input {
      flex: 1;
    }
    .note {
      font-size: var(--text-sm);
    }
  `,
})
export class GeneralSettings {
  protected readonly draft = new SettingsDraft<Settings>(DEFAULTS, () => General.Settings(), async (values) => {
    await General.SaveSettings(values);
    return values;
  });
  protected readonly values = this.draft.values;

  protected async dropped(paths: string[]): Promise<void> {
    this.draft.change({ defaultCollectionFolder: await ApplicationService.FolderOf(paths[0]) });
  }

  protected async choose(): Promise<void> {
    const folder = await ApplicationService.ChooseFolder('Folder for new collections', this.values().defaultCollectionFolder);
    if (folder) this.draft.change({ defaultCollectionFolder: folder });
  }
}
