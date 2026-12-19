import { Component, input, output } from '@angular/core';
import { ApplicationService } from '@backend/app';
import type { ClientCertificate } from '@backend/domain';
import { IconButton } from '@shared/icon-button';

/** Client certificates by host: PEM pairs or PFX files. */
@Component({
  selector: 'app-client-certificates-table',
  imports: [IconButton],
  template: `
    @for (certificate of certificates(); track $index; let index = $index) {
      <div class="row">
        <input type="checkbox" class="switch" [checked]="certificate.enabled" (change)="update(index, { enabled: $any($event.target).checked })" />
        <input class="text-input monospace host" [value]="certificate.hostPattern" placeholder="api.example.com or *.example.com:8443" (input)="update(index, { hostPattern: $any($event.target).value })" />
        <select class="text-input kind" [value]="certificate.kind" (change)="update(index, { kind: $any($event.target).value })">
          <option value="pem">PEM pair</option>
          <option value="pfx">PFX / P12</option>
        </select>
        @if (certificate.kind === 'pfx') {
          <button class="button small file" type="button" (click)="choose(index, 'pfxPath')">{{ name(certificate.pfxPath) || 'Choose the PFX…' }}</button>
        } @else {
          <button class="button small file" type="button" (click)="choose(index, 'certificatePath')">{{ name(certificate.certificatePath) || 'Certificate…' }}</button>
          <button class="button small file" type="button" (click)="choose(index, 'keyPath')">{{ name(certificate.keyPath) || 'Key…' }}</button>
        }
        <app-icon-button icon="trash" label="Delete the certificate" [size]="14" (pressed)="remove(index)" />
      </div>
    }
    <button class="button ghost small" type="button" (click)="add()">+ Add a client certificate</button>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--space-4);
    }
    .row {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      width: 100%;
    }
    .host {
      flex: 1;
    }
    .kind {
      width: 120px;
    }
    .file {
      max-width: 180px;
      overflow: hidden;
      text-overflow: ellipsis;
    }
  `,
})
export class ClientCertificatesTable {
  readonly certificates = input.required<ClientCertificate[]>();
  readonly certificatesChange = output<ClientCertificate[]>();

  protected update(index: number, change: Partial<ClientCertificate>): void {
    this.certificatesChange.emit(this.certificates().map((certificate, position) => (position === index ? { ...certificate, ...change } : certificate)));
  }

  protected remove(index: number): void {
    this.certificatesChange.emit(this.certificates().filter((_, position) => position !== index));
  }

  protected add(): void {
    this.certificatesChange.emit([...this.certificates(), { identifier: '', hostPattern: '', kind: 'pem', certificatePath: '', keyPath: '', pfxPath: '', enabled: true }]);
  }

  protected async choose(index: number, key: 'certificatePath' | 'keyPath' | 'pfxPath'): Promise<void> {
    const path = await ApplicationService.ChooseFile('Choose a certificate file', '');
    if (path) this.update(index, { [key]: path });
  }

  protected name(path: string): string {
    return path.split('/').pop() ?? '';
  }
}
