import { Component, inject, signal } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { Service as Network, type CertificateSettings, type ClientCertificate, type Exception } from '@backend/features/network';
import { ToastStore } from '@core/notifications/toast-store';
import { FileDrop } from '@shared/file-drop';
import { IconButton } from '@shared/icon-button';
import { SettingsDraft } from './settings-draft';

/** Certificate authorities, client certificates by host and trusted hosts. */
@Component({
  selector: 'app-certificate-settings',
  imports: [IconButton, FileDrop],
  template: `
    <section>
      <h3 class="card-title">Certificate authorities</h3>
      <div class="card">
        <div class="row stacked drop-area" appFileDrop="certificate-authority" (filesDropped)="draft.change({ customAuthorityPath: $event[0] })">
          <span class="row-text"><span class="row-label">Custom certificate authority</span><span class="row-hint">A PEM file of CA certificates trusted besides, or instead of, the system ones</span></span>
          <span class="path">
            <input class="text-input monospace" [value]="values().customAuthorityPath" placeholder="None" (change)="draft.change({ customAuthorityPath: $any($event.target).value })" />
            <button type="button" class="button small" (click)="chooseAuthority()">Choose</button>
            @if (values().customAuthorityPath) {
              <app-icon-button icon="close" label="Remove the file" [size]="14" (pressed)="draft.change({ customAuthorityPath: '' })" />
            }
          </span>
        </div>
        <label class="row">
          <span class="row-text"><span class="row-label">Keep the system roots</span><span class="row-hint">Off trusts only the custom file</span></span>
          <input type="checkbox" class="switch" [checked]="values().keepSystemRoots" (change)="draft.change({ keepSystemRoots: $any($event.target).checked })" />
        </label>
      </div>
    </section>
    <section>
      <h3 class="card-title">Client certificates</h3>
      <div class="card">
        @for (certificate of certificates(); track certificate.identifier) {
          <div class="row certificate drop-area" [appFileDrop]="'certificate:' + certificate.identifier" (filesDropped)="dropped(certificate, $event)">
            <input type="checkbox" class="switch" [checked]="certificate.enabled" (change)="save(certificate, { enabled: $any($event.target).checked })" aria-label="Enabled" />
            <input class="text-input monospace host" [value]="certificate.hostPattern" placeholder="api.example.com or *.example.com:8443" (change)="save(certificate, { hostPattern: $any($event.target).value })" />
            <select class="text-input" (change)="save(certificate, { kind: $any($event.target).value })">
              <option value="pem" [selected]="certificate.kind === 'pem'">PEM pair</option>
              <option value="pfx" [selected]="certificate.kind === 'pfx'">PFX / P12</option>
            </select>
            @if (certificate.kind === 'pfx') {
              <button class="button small" type="button" (click)="choose(certificate, 'pfxPath')">{{ fileName(certificate.pfxPath) || 'Choose the PFX' }}</button>
            } @else {
              <button class="button small" type="button" (click)="choose(certificate, 'certificatePath')">{{ fileName(certificate.certificatePath) || 'Certificate' }}</button>
              <button class="button small" type="button" (click)="choose(certificate, 'keyPath')">{{ fileName(certificate.keyPath) || 'Key' }}</button>
            }
            <input class="text-input passphrase" type="password" autocomplete="off" [placeholder]="certificate.passphraseSet ? 'Passphrase saved' : 'Passphrase'" (change)="savePassphrase(certificate, $any($event.target).value)" />
            <app-icon-button icon="trash" label="Delete the certificate" [size]="14" (pressed)="remove(certificate)" />
          </div>
        } @empty {
          <div class="row"><span class="row-hint">No client certificates. A collection can also have its own.</span></div>
        }
      </div>
      <button class="button small add" type="button" (click)="add()">Add a client certificate</button>
    </section>
    <section>
      <h3 class="card-title">Trusted hosts</h3>
      <div class="card">
        @for (exception of exceptions(); track exception.host + exception.port) {
          <div class="row">
            <span class="row-text">
              <span class="row-label monospace">{{ exception.host }}:{{ exception.port }}</span>
              <span class="row-hint">{{ exception.subject }}, trusted {{ day(exception.trustedAt) }}</span>
            </span>
            <app-icon-button icon="trash" label="Stop trusting this host" [size]="14" (pressed)="removeException(exception)" />
          </div>
        } @empty {
          <div class="row"><span class="row-hint">Hosts whose untrusted certificate you chose to trust show here.</span></div>
        }
      </div>
    </section>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
  styles: `
    .path {
      display: flex;
      align-items: center;
      gap: var(--space-3);
    }
    .path input {
      flex: 1;
    }
    .row.certificate {
      flex-wrap: nowrap;
      gap: var(--space-3);
    }
    .host {
      flex: 1;
      min-width: 160px;
    }
    .passphrase {
      width: 140px;
    }
    .add {
      margin-top: var(--space-4);
    }
  `,
})
export class CertificateSettingsPage {
  private readonly toasts = inject(ToastStore);
  protected readonly draft = new SettingsDraft<CertificateSettings>({ customAuthorityPath: '', keepSystemRoots: true }, () => Network.CertificateSettings(), async (values) => {
    await Network.SaveCertificateSettings(values);
    return values;
  });
  protected readonly values = this.draft.values;
  protected readonly certificates = signal<ClientCertificate[]>([]);
  protected readonly exceptions = signal<Exception[]>([]);

  constructor() {
    void this.load();
  }

  private async load(): Promise<void> {
    const [certificates, exceptions] = await Promise.all([Network.ClientCertificates(), Network.Exceptions()]);
    this.certificates.set(certificates ?? []);
    this.exceptions.set(exceptions ?? []);
  }

  protected fileName(path: string): string {
    return path.split('/').pop() ?? '';
  }

  protected day(value: string): string {
    return value ? new Date(value).toLocaleDateString() : '';
  }

  protected async chooseAuthority(): Promise<void> {
    const path = await ApplicationService.ChooseFile('Choose the CA file', '');
    if (path) this.draft.change({ customAuthorityPath: path });
  }

  protected async add(): Promise<void> {
    await this.store({ identifier: '', hostPattern: '', kind: 'pem', certificatePath: '', keyPath: '', pfxPath: '', enabled: true, passphraseSet: false }, null);
  }

  protected async choose(certificate: ClientCertificate, field: 'certificatePath' | 'keyPath' | 'pfxPath'): Promise<void> {
    const path = await ApplicationService.ChooseFile('Choose the file', '');
    if (path) await this.save(certificate, { [field]: path });
  }

  /** Puts dropped files where their extension says they belong. */
  protected async dropped(certificate: ClientCertificate, paths: string[]): Promise<void> {
    const change: Partial<ClientCertificate> = {};
    for (const path of paths) {
      if (/\.(pfx|p12)$/i.test(path)) Object.assign(change, { kind: 'pfx', pfxPath: path });
      else if (/\.key$/i.test(path)) Object.assign(change, { kind: 'pem', keyPath: path });
      else Object.assign(change, { kind: 'pem', certificatePath: path });
    }
    await this.save(certificate, change);
  }

  protected save(certificate: ClientCertificate, change: Partial<ClientCertificate>): Promise<void> {
    return this.store({ ...certificate, ...change }, null);
  }

  protected savePassphrase(certificate: ClientCertificate, passphrase: string): Promise<void> {
    return this.store(certificate, passphrase);
  }

  private async store(certificate: ClientCertificate, passphrase: string | null): Promise<void> {
    try {
      await Network.SaveClientCertificate(certificate, passphrase);
      await this.load();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected async remove(certificate: ClientCertificate): Promise<void> {
    await Network.DeleteClientCertificate(certificate.identifier);
    await this.load();
  }

  protected async removeException(exception: Exception): Promise<void> {
    await Network.DeleteException(exception.host, exception.port);
    await this.load();
  }
}
