import {
  Component,
  type ElementRef,
  DestroyRef,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { IconButton } from '@shared/icon-button';
import { I18nStore } from '@shared/i18n/i18n-store';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { AppearanceSettings } from './appearance-settings';
import { GeneralSettings } from './general-settings';
import { KeyboardShortcutSettings } from './keyboard-shortcut-settings';
import { NotificationSettings } from './notification-settings';
import { SettingsNavigation } from './settings-navigation';
import { revealSetting } from './settings-reveal';
import type { SettingsMatch } from './settings-search';
import { SETTINGS_SECTIONS, type SettingsSection } from './settings-sections';
import { EditorSettings } from './editor-settings';
import { RequestSettingsPage } from './request-settings-page';
import { ProxySettingsPage } from './proxy-settings';
import { CertificateSettingsPage } from './certificate-settings';
import { CookieSettings } from './cookie-settings';
import { ScriptSettingsPage } from './script-settings';
import { HistorySettings } from './history-settings';
import { AboutSettings } from './about-settings';
import { PluginSettings } from './plugin-settings';
import { UpdateSettings } from './update-settings';

/**
 * The settings, as a page over the window under the title bar. Every control
 * applies at once: there is no Save button.
 */
@Component({
  selector: 'app-settings-dialog',
  imports: [
    TranslatePipe,
    IconButton,
    SettingsNavigation,
    GeneralSettings,
    AppearanceSettings,
    NotificationSettings,
    KeyboardShortcutSettings,
    EditorSettings,
    RequestSettingsPage,
    ProxySettingsPage,
    CertificateSettingsPage,
    CookieSettings,
    ScriptSettingsPage,
    HistorySettings,
    PluginSettings,
    UpdateSettings,
    AboutSettings,
  ],
  host: { '(document:keydown.escape)': 'closeOnEscape($event)' },
  template: `
    <div class="page" role="dialog" aria-modal="true" [attr.aria-label]="'Settings' | t">
      <app-settings-navigation [current]="current()" (picked)="open($event)" (closed)="close()" />
      <main>
        <div class="column" [class.wide]="section().wide">
          <header>
            <div>
              <h2>{{ section().label | t }}</h2>
              <p>{{ section().description | t }}</p>
            </div>
            <app-icon-button icon="close" label="Close the settings" (pressed)="close()" />
          </header>
          <div class="body" #body>
            @switch (current()) {
              @case ('general') {
                <app-general-settings />
              }
              @case ('appearance') {
                <app-appearance-settings />
              }
              @case ('notifications') {
                <app-notification-settings />
              }
              @case ('keyboardShortcuts') {
                <app-keyboard-shortcut-settings />
              }
              @case ('editor') {
                <app-editor-settings />
              }
              @case ('requests') {
                <app-request-settings-page />
              }
              @case ('proxy') {
                <app-proxy-settings />
              }
              @case ('certificates') {
                <app-certificate-settings />
              }
              @case ('cookies') {
                <app-cookie-settings />
              }
              @case ('scripts') {
                <app-script-settings />
              }
              @case ('history') {
                <app-history-settings />
              }
              @case ('plugins') {
                <app-plugin-settings />
              }
              @case ('updates') {
                <app-update-settings />
              }
              @case ('about') {
                <app-about-settings />
              }
            }
          </div>
        </div>
      </main>
    </div>
  `,
  styleUrl: './settings-dialog.css',
})
export class SettingsDialog {
  protected readonly panels = inject(PanelsStore);
  private readonly confirmations = inject(ConfirmationStore);
  private readonly i18n = inject(I18nStore);
  protected readonly current = signal<SettingsSection>(
    SETTINGS_SECTIONS.find((section) => section.identifier === this.panels.settingsSection())
      ?.identifier ?? 'general',
  );
  protected readonly section = computed(
    () =>
      SETTINGS_SECTIONS.find((section) => section.identifier === this.current()) ??
      SETTINGS_SECTIONS[0],
  );
  private readonly body = viewChild.required<ElementRef<HTMLElement>>('body');
  private stopRevealing = (): void => undefined;

  constructor() {
    inject(DestroyRef).onDestroy(() => this.stopRevealing());
  }

  /** Opens a page and, when a setting was searched, shows where it is. */
  protected open(match: SettingsMatch): void {
    this.stopRevealing();
    this.current.set(match.section.identifier);
    this.panels.settingsSection.set(match.section.identifier);
    if (match.label) {
      this.stopRevealing = revealSetting(
        this.body().nativeElement,
        this.i18n.t(match.label),
        match.tab,
      );
    }
  }

  protected close(): void {
    this.panels.settingsOpen.set(false);
  }

  /** Escape closes the page, unless a menu or a dialog over it uses it. */
  protected closeOnEscape(event: Event): void {
    if (
      event.defaultPrevented ||
      this.confirmations.pending() ||
      document.querySelector('app-dialog-frame')
    ) {
      return;
    }
    this.close();
  }
}
