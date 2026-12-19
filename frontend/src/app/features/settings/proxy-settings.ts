import { Component, inject, signal } from '@angular/core';
import { Service as Network, type ProxySettings } from '@backend/features/network';
import { ToastStore } from '@core/notifications/toast-store';
import { SegmentedControl } from '@shared/segmented-control';

type ProxyMode = 'off' | 'system' | 'manual';

/** Off, the system proxy, or a manual one with its bypass list. */
@Component({
  selector: 'app-proxy-settings',
  imports: [SegmentedControl],
  template: `
    <app-segmented-control [options]="modes" [value]="mode()" (valueChange)="setMode($event)" />
    <p class="muted note">{{ settings().description }}</p>
    @if (mode() === 'manual') {
      <section>
        <h3 class="card-title">Manual proxy</h3>
        <div class="card">
          <div class="row">
            <span class="row-text"><span class="row-label">Protocol</span></span>
            <select class="text-input" (change)="edit({ protocol: $any($event.target).value })">
              @for (protocol of protocols; track protocol) {
                <option [value]="protocol" [selected]="protocol === settings().protocol">{{ protocol }}</option>
              }
            </select>
          </div>
          <div class="row">
            <span class="row-text"><span class="row-label">Host and port</span></span>
            <span class="pair">
              <input class="text-input monospace" placeholder="proxy.example.com" [value]="settings().host" (input)="edit({ host: $any($event.target).value })" />
              <input class="text-input monospace port" type="number" placeholder="8080" [value]="settings().port || ''" (input)="edit({ port: +$any($event.target).value })" />
            </span>
          </div>
          <div class="row">
            <span class="row-text"><span class="row-label">Username</span><span class="row-hint">Empty for none</span></span>
            <input class="text-input" [value]="settings().username" (input)="edit({ username: $any($event.target).value })" />
          </div>
          <div class="row">
            <span class="row-text"><span class="row-label">Proxy password</span><span class="row-hint">{{ settings().passwordSet ? 'Saved in the Keychain. Type to replace it' : 'Kept in the Keychain' }}</span></span>
            <input class="text-input" type="password" autocomplete="off" [placeholder]="settings().passwordSet ? '••••••' : ''" (input)="password.set($any($event.target).value); dirty.set(true)" />
          </div>
          <div class="row stacked">
            <span class="row-text"><span class="row-label">Bypass the proxy for</span><span class="row-hint">Hosts separated by commas. *.example.com and 10.0.0.0/8 work</span></span>
            <input class="text-input monospace" placeholder="localhost, 127.0.0.1, *.internal" [value]="settings().bypass" (input)="edit({ bypass: $any($event.target).value })" />
          </div>
        </div>
      </section>
      <div class="actions">
        @if (settings().passwordSet) {
          <button type="button" class="button" (click)="removePassword()">Remove the password</button>
        }
        <button type="button" class="button primary" [disabled]="!dirty()" (click)="save()">Save</button>
      </div>
    }
    <p class="muted note">A collection can use its own proxy, in its settings.</p>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
  styles: `
    .note {
      font-size: var(--text-sm);
    }
    .pair {
      display: flex;
      gap: var(--space-3);
    }
    .port {
      width: 90px;
    }
    .actions {
      display: flex;
      justify-content: flex-end;
      gap: var(--space-4);
    }
  `,
})
export class ProxySettingsPage {
  private readonly toasts = inject(ToastStore);
  protected readonly modes = [
    { value: 'off' as ProxyMode, label: 'Off' },
    { value: 'system' as ProxyMode, label: 'System' },
    { value: 'manual' as ProxyMode, label: 'Manual' },
  ];
  protected readonly protocols = ['http', 'https', 'socks4', 'socks5'];
  protected readonly settings = signal<ProxySettings>({ mode: 'system', protocol: 'http', host: '', port: 0, username: '', bypass: '', passwordSet: false, description: '' });
  protected readonly mode = signal<ProxyMode>('system');
  protected readonly password = signal<string | null>(null);
  protected readonly dirty = signal(false);

  constructor() {
    void this.load();
  }

  private async load(): Promise<void> {
    const settings = await Network.ProxySettings();
    this.settings.set(settings);
    this.mode.set(settings.mode as ProxyMode);
    this.password.set(null);
    this.dirty.set(false);
  }

  protected edit(change: Partial<ProxySettings>): void {
    this.settings.update((settings) => ({ ...settings, ...change }));
    this.dirty.set(true);
  }

  protected setMode(mode: ProxyMode): void {
    this.mode.set(mode);
    this.settings.update((settings) => ({ ...settings, mode }));
    if (mode !== 'manual') void this.save();
    else this.dirty.set(true);
  }

  protected async removePassword(): Promise<void> {
    this.password.set('');
    await this.save();
  }

  protected async save(): Promise<void> {
    try {
      await Network.SaveProxySettings(this.settings(), this.password());
      await this.load();
      this.toasts.show('The proxy is saved.', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
