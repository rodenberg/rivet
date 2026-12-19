import { Component, inject, signal } from '@angular/core';
import { Service as PluginsService, type Description } from '@backend/features/plugins';
import { ToastStore } from '@core/notifications/toast-store';
import { PluginListItem } from './plugin-list-item';

/** The installed plugins, enabled or not, and the folder they live in. */
@Component({
  selector: 'app-plugin-settings',
  imports: [PluginListItem],
  template: `
    <section>
      <h3 class="card-title">Installed</h3>
      <div class="card">
        @for (plugin of plugins(); track plugin.directory) {
          <app-plugin-list-item [plugin]="plugin" (toggled)="setEnabled(plugin, $event)" />
        } @empty {
          <div class="row">
            <span class="row-text"><span class="row-label">No plugin installed</span><span class="row-hint">Copy a plugin folder into the plugins folder, then reload</span></span>
          </div>
        }
      </div>
    </section>
    <section>
      <h3 class="card-title">Folder</h3>
      <div class="card">
        <div class="row">
          <span class="row-text">
            <span class="row-label">Plugins folder</span>
            <span class="row-hint monospace">{{ directory() }}</span>
          </span>
          <button type="button" class="button" (click)="reload()">Reload</button>
          <button type="button" class="button" (click)="show()">Show in Finder</button>
        </div>
        <div class="row">
          <span class="row-text">
            <span class="row-label">What a plugin can do</span>
            <span class="row-hint">A plugin is a folder with a plugin.json. It can add themes, stylesheets, status bar items and commands. It runs no code.</span>
          </span>
        </div>
      </div>
    </section>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class PluginSettings {
  private readonly toasts = inject(ToastStore);
  protected readonly plugins = signal<Description[]>([]);
  protected readonly directory = signal('');

  constructor() {
    void this.load(PluginsService.List());
    void PluginsService.Directory().then((directory) => this.directory.set(directory));
  }

  protected async reload(): Promise<void> {
    await this.load(PluginsService.Reload());
  }

  protected async setEnabled(plugin: Description, enabled: boolean): Promise<void> {
    await this.load(PluginsService.SetEnabled(plugin.identifier, enabled));
  }

  protected async show(): Promise<void> {
    try {
      await PluginsService.ShowDirectory();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  private async load(request: Promise<Description[] | null>): Promise<void> {
    try {
      this.plugins.set((await request) ?? []);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
