import type { IconName } from '@shared/icon';

/** Names a page of the settings. */
export type SettingsSection =
  | 'general'
  | 'appearance'
  | 'editor'
  | 'notifications'
  | 'keyboardShortcuts'
  | 'requests'
  | 'proxy'
  | 'certificates'
  | 'cookies'
  | 'scripts'
  | 'history'
  | 'plugins'
  | 'updates'
  | 'about';

/** A page of the settings. */
export interface SectionDefinition {
  identifier: SettingsSection;
  label: string;
  icon: IconName;
  description: string;
  /** Sections with a table use the whole width. */
  wide?: boolean;
}

/** The pages of the settings, in the groups of plan section 7.17. */
export const SETTINGS_GROUPS: { label: string; sections: SectionDefinition[] }[] = [
  {
    label: 'Application',
    sections: [
      { identifier: 'general', label: 'General', icon: 'settings', description: 'Tabs, saving and the folder for new collections' },
      { identifier: 'appearance', label: 'Appearance', icon: 'sun', description: 'Light, dark, themes, fonts and the layout' },
      { identifier: 'editor', label: 'Editor', icon: 'code', description: 'How the code editors look and behave' },
      { identifier: 'notifications', label: 'Notifications', icon: 'bell', description: 'When Rivet tells you a request or a run finished' },
      { identifier: 'keyboardShortcuts', label: 'Shortcuts', icon: 'keyboard', description: 'Change a shortcut, or turn it off', wide: true },
    ],
  },
  {
    label: 'Sending',
    sections: [
      { identifier: 'requests', label: 'Requests', icon: 'send', description: 'Timeout, redirects, TLS and size limits' },
      { identifier: 'proxy', label: 'Proxy', icon: 'globe', description: 'Off, the system proxy or a manual one' },
      { identifier: 'certificates', label: 'Certificates', icon: 'shield', description: 'Certificate authorities, client certificates and trusted hosts', wide: true },
      { identifier: 'cookies', label: 'Cookies', icon: 'cookie', description: 'The cookie jar' },
      { identifier: 'scripts', label: 'Scripts', icon: 'braces', description: 'What scripts may do and for how long' },
    ],
  },
  {
    label: 'Data',
    sections: [
      { identifier: 'history', label: 'History', icon: 'clock', description: 'What is kept of sent requests and runs' },
      { identifier: 'plugins', label: 'Plugins', icon: 'plug', description: 'Themes, styles, commands and status bar items from plugin folders' },
      { identifier: 'updates', label: 'Updates', icon: 'downloadSimple', description: 'Automatic checks, the version and what changed' },
      { identifier: 'about', label: 'About', icon: 'info', description: 'Version, licenses and the data folder' },
    ],
  },
];

export const SETTINGS_SECTIONS = SETTINGS_GROUPS.flatMap((group) => group.sections);
