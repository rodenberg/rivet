import { computed, inject, Injectable, signal } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { Service as PluginsService, type Action, type UserInterface } from '@backend/features/plugins';
import { ToastStore } from '@core/notifications/toast-store';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { CommandRegistry } from '@core/shortcuts/command-registry';
import {
  acceptedShortcut,
  PLUGIN_COMMAND_PREFIX,
  pluginCommands,
  pluginStatusBarItems,
} from './plugin-actions';

/** Attribute marking the style elements a plugin added to the document. */
const PLUGIN_STYLE_ATTRIBUTE = 'data-plugin';

/**
 * Applies what the enabled plugins change in the interface: their stylesheets
 * after the application's own, their commands in the palette and their items
 * in the status bar. Everything is reapplied when the plugins change.
 */
@Injectable({ providedIn: 'root' })
export class PluginInterfaceStore {
  private readonly commands = inject(CommandRegistry);
  private readonly toasts = inject(ToastStore);
  readonly interfaces = signal<UserInterface[]>([]);
  readonly statusBarItems = computed(() => pluginStatusBarItems(this.interfaces()));
  private unregisterCommands: () => void = () => undefined;

  constructor() {
    void this.refresh();
    onRuntimeEvent('plugins:changed', () => void this.refresh());
  }

  async refresh(): Promise<void> {
    try {
      this.apply((await PluginsService.UserInterface()) ?? []);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  /** Opens the page of an action or runs the application command it names. */
  run(action: Action): void {
    if (action.url) {
      void ApplicationService.OpenURL(action.url).catch((error: unknown) =>
        this.toasts.showFailure(error),
      );
    } else if (action.command && !action.command.startsWith(PLUGIN_COMMAND_PREFIX)) {
      this.commands.run(action.command);
    }
  }

  private apply(interfaces: UserInterface[]): void {
    applyStyles(interfaces);
    this.interfaces.set(interfaces);
    this.registerCommands();
  }

  private registerCommands(): void {
    this.unregisterCommands();
    const taken = this.commands
      .commands()
      .filter((command) => !command.identifier.startsWith(PLUGIN_COMMAND_PREFIX))
      .map((command) => command.shortcut);
    this.unregisterCommands = this.commands.register(
      ...pluginCommands(this.interfaces()).map((command) => ({
        identifier: command.identifier,
        title: command.title,
        group: command.pluginName,
        icon: command.icon,
        shortcut: acceptedShortcut(command.shortcut, taken),
        run: () => this.run(command.action),
      })),
    );
  }
}

/** Replaces the plugin style elements, appended last so that they win. */
function applyStyles(interfaces: UserInterface[]): void {
  for (const element of document.head.querySelectorAll(`style[${PLUGIN_STYLE_ATTRIBUTE}]`)) {
    element.remove();
  }
  for (const plugin of interfaces) {
    for (const style of plugin.styles ?? []) {
      const element = document.createElement('style');
      element.setAttribute(PLUGIN_STYLE_ATTRIBUTE, plugin.pluginIdentifier);
      element.textContent = style;
      document.head.append(element);
    }
  }
}
