import type { SettingsSection } from './settings-sections';

/** A setting the search can find. */
export interface IndexedSetting {
  /** Its label, in English, as its page shows it. */
  label: string;
  hint?: string;
  /** The name of the tab it is on, for pages with tabs. */
  tab?: string;
}

/**
 * The settings of each page with the texts their page shows: a page not on
 * screen cannot be searched, so the labels are listed here.
 */
export const SETTINGS_INDEX: Partial<Record<SettingsSection, IndexedSetting[]>> = {
  general: [
    { label: 'Start with the last tabs' },
    { label: 'Preview tabs', hint: 'A single click opens a request in a tab that the next click replaces' },
    { label: 'Confirm before closing unsaved tabs' },
    { label: 'Save automatically' },
    { label: 'Folder for new collections' },
  ],
  appearance: [
    { label: 'Appearance', hint: 'Light, dark or the system' },
    { label: 'Response layout', hint: 'Beside or below the request' },
    { label: 'Font size' },
    { label: 'Animations' },
    { label: 'Themes' },
  ],
  editor: [{ label: 'Editor font size' }, { label: 'Wrap long lines' }, { label: 'Line numbers' }, { label: 'Tab size' }, { label: 'Close brackets automatically' }],
  notifications: [{ label: 'System notifications' }, { label: 'Long requests' }, { label: 'Run finished' }, { label: 'Request finished' }],
  keyboardShortcuts: [{ label: 'Send the request' }, { label: 'Command palette' }],
  requests: [
    { label: 'Timeout' },
    { label: 'Follow redirects' },
    { label: 'Maximum redirects' },
    { label: 'Keep the Authorization header on redirects' },
    { label: 'Verify TLS certificates', hint: 'SSL' },
    { label: 'Encode the URL' },
    { label: 'HTTP version' },
    { label: 'User-Agent' },
    { label: 'Send Cache-Control: no-cache' },
    { label: 'Display limit' },
    { label: 'Body limit' },
    { label: 'Sign in through the system browser', hint: 'OAuth 2' },
  ],
  proxy: [{ label: 'Proxy' }, { label: 'Bypass the proxy for' }, { label: 'Proxy password' }],
  certificates: [{ label: 'Custom certificate authority', hint: 'CA file' }, { label: 'Keep the system roots' }, { label: 'Client certificates' }, { label: 'Trusted hosts' }],
  cookies: [{ label: 'Store cookies' }, { label: 'Send cookies' }, { label: 'Clear the cookies on exit' }, { label: 'Open the cookie jar' }],
  scripts: [{ label: 'Script timeout' }, { label: 'Allow scripts to send requests' }],
  history: [
    { label: 'Keep a history' },
    { label: 'Keep for' },
    { label: 'Most entries' },
    { label: 'Keep response bodies' },
    { label: 'Runs kept per collection' },
    { label: 'Clear the history' },
  ],
  plugins: [{ label: 'Plugins folder', hint: 'plugin.json' }, { label: 'Show in Finder' }, { label: 'Reload' }],
  updates: [{ label: 'Check now', hint: 'Check for updates' }, { label: 'Check for updates automatically' }, { label: 'Wait before offering a release' }],
  about: [{ label: 'Version' }, { label: 'Data folder' }, { label: 'Licenses' }],
};
