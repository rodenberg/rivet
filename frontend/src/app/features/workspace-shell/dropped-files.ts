import { Injectable, inject } from '@angular/core';
import { Service as Importing } from '@backend/features/importing';
import { CollectionsStore } from '@core/collections/collections-store';
import { ToastStore } from '@core/notifications/toast-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { PanelsStore } from '@core/workspace/panels-store';

/**
 * What happens to files and folders dropped on the window: a collection
 * folder opens, anything that can be imported goes to the import dialog.
 */
@Injectable({ providedIn: 'root' })
export class DroppedFiles {
  private readonly collections = inject(CollectionsStore);
  private readonly tabs = inject(TabsStore);
  private readonly panels = inject(PanelsStore);
  private readonly toasts = inject(ToastStore);

  async open(paths: string[]): Promise<void> {
    try {
      const found = (await Importing.Inspect(paths)) ?? [];
      for (const item of found.filter((candidate) => candidate.kind === 'collection')) {
        const summary = await this.collections.open(item.path);
        if (!summary) continue;
        await this.collections.setCollectionExpanded(summary.identifier, true);
        this.tabs.openSettingsTab('collection', summary.identifier);
        this.toasts.show(`Opened ${summary.name}.`, 'success');
      }
      const importable = found.filter((item) => item.kind === 'requests' || item.kind === 'environment');
      if (importable.length) this.panels.openImport('', importable);
      for (const item of found.filter((candidate) => candidate.kind === 'unsupported').slice(0, 3)) {
        this.toasts.show(item.message, 'warning');
      }
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
