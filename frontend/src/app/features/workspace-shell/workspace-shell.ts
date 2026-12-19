import { Component, computed, inject } from '@angular/core';
import { ThemeLoader } from '@core/theme/theme-loader';
import { ThemeStore } from '@core/theme/theme-store';
import { FontSizeStore } from '@core/theme/font-size-store';
import { MotionStore } from '@core/theme/motion-store';
import { WindowChrome } from '@core/runtime/window-chrome';
import { PanelsStore } from '@core/workspace/panels-store';
import { EnvironmentsStore } from '@core/environments/environments-store';
import { PluginInterfaceStore } from '@core/plugins/plugin-interface-store';
import { UpdateStore } from '@core/updates/update-store';
import { ResizeHandle } from '@shared/resize-handle';
import { CommandPalette } from '@features/command-palette/command-palette';
import { SettingsDialog } from '@features/settings/settings-dialog';
import { Sidebar } from '@features/sidebar/sidebar';
import { SidebarRail } from '@features/sidebar/sidebar-rail';
import { EnvironmentsDialog } from '@features/environments/environments-dialog';
import { ImportDialog } from '@features/import/import-dialog';
import { CodeDialog } from '@features/code/code-dialog';
import { CookiesDialog } from '@features/cookies/cookies-dialog';
import { PromptDialog } from '@features/prompts/prompt-dialog';
import { NewCollectionDialog } from '@features/dialogs/new-collection-dialog';
import { NewRequestDialog } from '@features/dialogs/new-request-dialog';
import { SaveToDialog } from '@features/dialogs/save-to-dialog';
import { ScriptsNotice } from '@features/dialogs/scripts-notice';
import { VariablesDialog } from '@features/dialogs/variables-dialog';
import { UpdateDialog } from '@features/updates/update-dialog';
import { WorkspaceCommands } from './workspace-commands';
import { ConfirmationDialog } from './confirmation-dialog';
import { TextPromptDialog } from './text-prompt-dialog';
import { ContextMenu } from './context-menu';
import { MainArea } from './main-area';
import { StatusBar } from './status-bar';
import { TitleBar } from './title-bar';
import { ToastStack } from './toast-stack';
import { WindowEvents } from './window-events';
import { DroppedFiles } from './dropped-files';
import { FileDropStore, WINDOW_DROP_TARGET } from '@core/files/file-drop-store';

const SIDEBAR_MINIMUM_WIDTH = 200;
const SIDEBAR_MAXIMUM_WIDTH = 480;
const DEFAULT_SIDEBAR_WIDTH = 264;

/**
 * The window: title bar, sidebar, the tabs and the status bar. Dialogs load
 * on first use.
 */
@Component({
  selector: 'app-workspace-shell',
  imports: [
    TitleBar,
    StatusBar,
    MainArea,
    Sidebar,
    SidebarRail,
    ResizeHandle,
    ToastStack,
    ContextMenu,
    ConfirmationDialog,
    TextPromptDialog,
    CommandPalette,
    SettingsDialog,
    EnvironmentsDialog,
    ImportDialog,
    CodeDialog,
    CookiesDialog,
    PromptDialog,
    NewCollectionDialog,
    NewRequestDialog,
    SaveToDialog,
    ScriptsNotice,
    VariablesDialog,
    UpdateDialog,
  ],
  host: {
    '[attr.data-file-drop-target]': 'dropTarget',
    '[class.without-sidebar]': 'panels.sidebarHidden()',
    '[style.--sidebar-width.px]': 'sidebarWidth()',
  },
  template: `
    <app-title-bar class="title-bar" />
    @if (!panels.sidebarHidden()) {
      <aside class="sidebar">
        <app-sidebar />
        <app-resize-handle class="sidebar-handle" label="Resize the sidebar" (moved)="resizeSidebar($event)" (reset)="panels.setSidebarWidth(defaultSidebarWidth)" />
      </aside>
    } @else {
      <aside class="sidebar">
        <app-sidebar-rail />
      </aside>
    }
    <app-main-area class="main" />
    <app-status-bar class="status" />

    <app-toast-stack />
    <app-context-menu />
    @defer (when panels.paletteOpen()) {
      @if (panels.paletteOpen()) {
        <app-command-palette />
      }
    }
    @defer (when panels.settingsOpen()) {
      @if (panels.settingsOpen()) {
        <app-settings-dialog />
      }
    }
    @defer (when environments.dialogOpen()) {
      @if (environments.dialogOpen()) {
        <app-environments-dialog />
      }
    }
    @defer (when panels.importOpen()) {
      @if (panels.importOpen()) {
        <app-import-dialog />
      }
    }
    @defer (when !!panels.codeTarget()) {
      @if (panels.codeTarget()) {
        <app-code-dialog />
      }
    }
    @defer (when panels.cookiesOpen()) {
      @if (panels.cookiesOpen()) {
        <app-cookies-dialog />
      }
    }
    @if (panels.newCollectionOpen()) {
      <app-new-collection-dialog />
    }
    @if (panels.newRequestTarget()) {
      <app-new-request-dialog />
    }
    @if (panels.saveTarget()) {
      <app-save-to-dialog />
    }
    @if (panels.variablesOpen()) {
      <app-variables-dialog />
    }
    @if (updates.dialogOpen()) {
      <app-update-dialog />
    }
    <!-- Last, so a question asked from another dialog shows over it. -->
    @if (!panels.importOpen()) {
      <app-scripts-notice />
    }
    <app-prompt-dialog />
    <app-text-prompt-dialog />
    <app-confirmation-dialog />
    <div class="drop-hint" aria-hidden="true"><span>Drop to open a collection or import files</span></div>
  `,
  styleUrl: './workspace-shell.css',
})
export class WorkspaceShell {
  protected readonly panels = inject(PanelsStore);
  protected readonly environments = inject(EnvironmentsStore);
  protected readonly updates = inject(UpdateStore);
  protected readonly defaultSidebarWidth = DEFAULT_SIDEBAR_WIDTH;
  protected readonly sidebarWidth = computed(() => this.panels.sidebarWidth());

  protected readonly dropTarget = WINDOW_DROP_TARGET;

  protected resizeSidebar(delta: number): void {
    const width = this.panels.sidebarWidth() + delta;
    this.panels.setSidebarWidth(Math.max(SIDEBAR_MINIMUM_WIDTH, Math.min(width, SIDEBAR_MAXIMUM_WIDTH)));
  }

  constructor() {
    inject(ThemeStore);
    inject(ThemeLoader);
    inject(FontSizeStore);
    inject(MotionStore);
    inject(WindowChrome);
    inject(WorkspaceCommands);
    inject(WindowEvents);
    const droppedFiles = inject(DroppedFiles);
    inject(FileDropStore).register(WINDOW_DROP_TARGET, (paths) => void droppedFiles.open(paths));
    // After the commands, so a plugin shortcut cannot take one of theirs.
    inject(PluginInterfaceStore);
    void this.updates.start();
  }
}
