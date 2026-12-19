import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { Service as Collections } from '@backend/features/collections';
import type { Folder } from '@backend/domain';
import { TabsStore, type WorkspaceTab } from '@core/tabs/tabs-store';
import { CollectionsStore } from '@core/collections/collections-store';
import { ToastStore } from '@core/notifications/toast-store';
import { TabStrip, type TabDefinition } from '@shared/tab-strip';
import { Icon } from '@shared/icon';
import { CollectionActions } from '@features/sidebar/collection-actions';
import { DefaultsEditor, normalizeDefaults } from './defaults-editor';

/** A folder tab: what everything inside it inherits. */
@Component({
  selector: 'app-folder-view',
  imports: [TabStrip, Icon, DefaultsEditor],
  host: { '(document:keydown)': 'saveShortcut($event)' },
  template: `
    <header>
      <app-icon name="folder" [size]="22" />
      <div class="title">
        <h2>{{ draft()?.name ?? '' }}</h2>
        <span class="path">{{ collections.name(tab().collectionIdentifier) }} / {{ tab().relativePath }}</span>
      </div>
      <span class="spacer"></span>
      <button class="button small" type="button" (click)="actions.run(tab().collectionIdentifier, tab().relativePath)">Run the folder</button>
      <button class="button primary small" type="button" [disabled]="!dirty()" (click)="save()">{{ dirty() ? 'Save' : 'Saved' }}</button>
    </header>
    <app-tab-strip [tabs]="sections" [selected]="section()" (selectedChange)="tabs.setViewState(tab().identifier, { section: $event })" />
    <div class="content">
      @if (draft(); as draft) {
        @if (section() === 'headers') {
          <div class="tags">
            <span class="field-label">Tags, for the runner</span>
            <input class="text-input" [value]="(draft.defaults.tags ?? []).join(', ')" placeholder="smoke, slow" (change)="setTags($any($event.target).value)" />
          </div>
        }
        <app-defaults-editor [defaults]="draft.defaults" [section]="section()" [collectionIdentifier]="tab().collectionIdentifier" [relativePath]="tab().relativePath" (defaultsChange)="update({ defaults: $event })" />
      }
    </div>
  `,
  styleUrl: './settings-view.css',
  styles: `
    .tags {
      display: flex;
      align-items: center;
      gap: var(--space-5);
      max-width: 520px;
      margin-bottom: var(--space-5);
    }
  `,
})
export class FolderView {
  readonly tab = input.required<WorkspaceTab>();
  protected readonly tabs = inject(TabsStore);
  protected readonly collections = inject(CollectionsStore);
  protected readonly actions = inject(CollectionActions);
  private readonly toasts = inject(ToastStore);
  protected readonly sections: TabDefinition[] = [
    { identifier: 'headers', label: 'Headers' },
    { identifier: 'auth', label: 'Auth' },
    { identifier: 'vars', label: 'Vars' },
    { identifier: 'script', label: 'Script' },
    { identifier: 'tests', label: 'Tests' },
    { identifier: 'docs', label: 'Docs' },
  ];
  protected readonly section = computed(() => this.tab().viewState.section ?? 'headers');
  protected readonly saved = signal<Folder | undefined>(undefined);
  protected readonly draft = signal<Folder | undefined>(undefined);
  protected readonly dirty = computed(() => JSON.stringify(this.draft()) !== JSON.stringify(this.saved()));

  constructor() {
    effect(() => {
      const tab = this.tab();
      void Collections.ReadFolder(tab.collectionIdentifier, tab.relativePath).then(
        (folder) => {
          const normalized = { ...folder, defaults: normalizeDefaults(folder.defaults) };
          this.saved.set(structuredClone(normalized));
          this.draft.set(normalized);
        },
        (error) => this.toasts.showFailure(error),
      );
    });
  }

  protected update(change: Partial<Folder>): void {
    this.draft.update((draft) => (draft ? { ...draft, ...change } : draft));
  }

  protected setTags(text: string): void {
    const draft = this.draft();
    if (!draft) return;
    this.update({ defaults: { ...draft.defaults, tags: text.split(',').map((tag) => tag.trim()).filter(Boolean) } });
  }

  protected async save(): Promise<void> {
    const draft = this.draft();
    if (!draft) return;
    try {
      await Collections.SaveFolder(this.tab().collectionIdentifier, draft);
      this.saved.set(structuredClone(draft));
      this.toasts.show('Saved.', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected saveShortcut(event: KeyboardEvent): void {
    if ((event.metaKey || event.ctrlKey) && event.key === 's' && this.tabs.focusedIdentifier() === this.tab().identifier) {
      event.preventDefault();
      event.stopPropagation();
      void this.save();
    }
  }
}
