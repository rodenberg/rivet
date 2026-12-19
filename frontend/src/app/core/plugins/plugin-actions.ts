import type { Action, UserInterface } from '@backend/features/plugins';
import { isIconName, type IconName } from '@shared/icon';

/** Prefix of the commands plugins add, which plugin actions cannot run. */
export const PLUGIN_COMMAND_PREFIX = 'plugin.';

/** The modifiers one of which a plugin shortcut needs. */
const PLUGIN_SHORTCUT_MODIFIERS: ReadonlySet<string> = new Set(['Mod', 'Control']);

/** A status bar item or a command of a plugin, ready to show. */
export interface PluginAction {
  /** The command identifier: plugin.<plugin>.<action>. */
  identifier: string;
  pluginIdentifier: string;
  pluginName: string;
  title: string;
  tooltip: string;
  icon?: IconName;
  shortcut?: string;
  action: Action;
}

/** The identifier of the command of a plugin action. */
export function pluginCommandIdentifier(pluginIdentifier: string, identifier: string): string {
  return `${PLUGIN_COMMAND_PREFIX}${pluginIdentifier}.${identifier}`;
}

/** The status bar items of the enabled plugins, in their load order. */
export function pluginStatusBarItems(interfaces: readonly UserInterface[]): PluginAction[] {
  return interfaces.flatMap((plugin) =>
    (plugin.statusBarItems ?? []).map((action) => toPluginAction(plugin, action)),
  );
}

/** The commands of the enabled plugins, in their load order. */
export function pluginCommands(interfaces: readonly UserInterface[]): PluginAction[] {
  return interfaces.flatMap((plugin) =>
    (plugin.commands ?? []).map((action) => toPluginAction(plugin, action)),
  );
}

/**
 * The shortcut a plugin asks for, when it cannot swallow typing: it needs
 * Mod or Control, so that a plugin cannot take the keys typed in an editor,
 * and it cannot take a shortcut the application already uses.
 */
export function acceptedShortcut(
  shortcut: string | undefined,
  takenShortcuts: readonly (string | undefined)[],
): string | undefined {
  if (!shortcut) {
    return undefined;
  }
  const parts = shortcut.split('+');
  if (parts.length < 2 || !parts.some((part) => PLUGIN_SHORTCUT_MODIFIERS.has(part))) {
    return undefined;
  }
  const lowered = shortcut.toLowerCase();
  return takenShortcuts.some((taken) => taken?.toLowerCase() === lowered) ? undefined : shortcut;
}

function toPluginAction(plugin: UserInterface, action: Action): PluginAction {
  return {
    identifier: pluginCommandIdentifier(plugin.pluginIdentifier, action.identifier),
    pluginIdentifier: plugin.pluginIdentifier,
    pluginName: plugin.pluginName,
    title: action.title,
    tooltip: action.tooltip || action.title,
    icon: action.icon && isIconName(action.icon) ? action.icon : undefined,
    shortcut: action.shortcut || undefined,
    action,
  };
}
