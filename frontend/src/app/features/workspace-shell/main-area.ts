import { Component, inject } from '@angular/core';
import { TabsStore } from '@core/tabs/tabs-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { ResizeHandle } from '@shared/resize-handle';
import { RequestTabs } from '@features/tabs/request-tabs';
import { RequestView } from '@features/request/request-view';
import { CollectionView } from '@features/collection-settings/collection-view';
import { FolderView } from '@features/collection-settings/folder-view';
import { RunnerView } from '@features/runner/runner-view';
import { Welcome } from '@features/welcome/welcome';
import { ConsolePanel } from '@features/console/console-panel';

/** The tabs, the focused tab's content, and the console under it. */
@Component({
  selector: 'app-main-area',
  imports: [RequestTabs, RequestView, CollectionView, FolderView, RunnerView, Welcome, ConsolePanel, ResizeHandle],
  template: `
    <app-request-tabs />
    <div class="frame">
      @if (tabs.focused(); as tab) {
        @switch (tab.kind) {
          @case ('collection') {
            <app-collection-view [tab]="tab" />
          }
          @case ('folder') {
            <app-folder-view [tab]="tab" />
          }
          @case ('runner') {
            <app-runner-view [tab]="tab" />
          }
          @default {
            @for (current of [tab]; track current.identifier) {
              <app-request-view [tab]="current" />
            }
          }
        }
      } @else if (tabs.restored()) {
        <app-welcome />
      }
    </div>
    @if (panels.consoleOpen()) {
      <div class="console" [style.height.px]="panels.consoleHeight()">
        <app-resize-handle axis="vertical" label="Resize the console" (moved)="panels.setConsoleHeight(panels.consoleHeight() - $event)" (reset)="panels.setConsoleHeight(286)" />
        <app-console-panel />
      </div>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      min-width: 0;
      min-height: 0;
      padding-right: var(--space-5);
    }
    .frame {
      flex: 1;
      min-height: 0;
      overflow: hidden;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-surface);
    }
    .frame > * {
      height: 100%;
    }
    .console {
      position: relative;
      flex: none;
      margin-top: var(--space-4);
      overflow: hidden;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
    }
    .console app-resize-handle {
      position: absolute;
      top: -4px;
      left: 0;
      right: 0;
      z-index: 2;
    }
  `,
})
export class MainArea {
  protected readonly tabs = inject(TabsStore);
  protected readonly panels = inject(PanelsStore);
}
