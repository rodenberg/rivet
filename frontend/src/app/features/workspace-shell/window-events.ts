import { Injectable, inject } from '@angular/core';
import type { NavigateEvent } from '@backend/domain';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { PanelsStore } from '@core/workspace/panels-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { splitTarget } from './navigation';

/**
 * Follows what the application asks of the window, such as a clicked
 * notification: "run:<id>" opens the run, "tab:<id>" focuses the tab.
 */
@Injectable({ providedIn: 'root' })
export class WindowEvents {
  private readonly panels = inject(PanelsStore);
  private readonly tabs = inject(TabsStore);

  constructor() {
    onRuntimeEvent<NavigateEvent>('app:navigate', (event) => this.navigate(event.screen));
    window.addEventListener('beforeunload', (event) => {
      if (this.tabs.tabs().some((tab) => tab.kind === 'request' && this.tabs.isDirty(tab))) {
        // Drafts are kept in the database, so nothing is lost; this only warns.
        event.preventDefault();
      }
    });
  }

  navigate(target: string): void {
    const [kind, value] = splitTarget(target);
    switch (kind) {
      case 'tab':
        if (this.tabs.find(value)) this.tabs.focus(value);
        return;
      case 'run': {
        const runner = this.tabs.tabs().find((tab) => tab.kind === 'runner' && tab.viewState.runIdentifier === value);
        if (runner) this.tabs.focus(runner.identifier);
        return;
      }
      case 'settings':
        this.panels.openSettings(value || 'general');
        return;
    }
  }
}
