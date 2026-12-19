import { Component } from '@angular/core';
import { Service as Network, type RequestSettings } from '@backend/features/network';
import { NumberField } from './number-field';
import { SettingsDraft } from './settings-draft';

const MEGABYTE = 1024 * 1024;

const DEFAULTS: RequestSettings = {
  timeoutMilliseconds: 0,
  followRedirects: true,
  maximumRedirects: 5,
  forwardAuthorization: false,
  verifyTls: true,
  encodeUrl: true,
  httpVersion: 'auto',
  userAgent: '',
  sendNoCache: true,
  displayLimitBytes: 10 * MEGABYTE,
  bodyLimitBytes: 0,
  oauthSystemBrowser: true,
};

/** The defaults of every send; a collection or a request can override most. */
@Component({
  selector: 'app-request-settings-page',
  imports: [NumberField],
  template: `
    <section>
      <h3 class="card-title">Sending</h3>
      <div class="card">
        <div class="row">
          <span class="row-text"><span class="row-label">Timeout</span><span class="row-hint">0 waits for ever</span></span>
          <app-number-field [value]="values().timeoutMilliseconds" [maximum]="3600000" [step]="500" unit="ms" label="Timeout" (changed)="draft.change({ timeoutMilliseconds: $event })" />
        </div>
        <label class="row">
          <span class="row-text"><span class="row-label">Follow redirects</span></span>
          <input type="checkbox" class="switch" [checked]="values().followRedirects" (change)="draft.change({ followRedirects: $any($event.target).checked })" />
        </label>
        @if (values().followRedirects) {
          <div class="row">
            <span class="row-text"><span class="row-label">Maximum redirects</span></span>
            <app-number-field [value]="values().maximumRedirects" [minimum]="1" [maximum]="50" label="Maximum redirects" (changed)="draft.change({ maximumRedirects: $event })" />
          </div>
          <label class="row">
            <span class="row-text"><span class="row-label">Keep the Authorization header on redirects</span><span class="row-hint">Also to another host. Off is safer</span></span>
            <input type="checkbox" class="switch" [checked]="values().forwardAuthorization" (change)="draft.change({ forwardAuthorization: $any($event.target).checked })" />
          </label>
        }
        <label class="row">
          <span class="row-text"><span class="row-label">Verify TLS certificates</span><span class="row-hint">Off sends to any certificate without asking</span></span>
          <input type="checkbox" class="switch" [checked]="values().verifyTls" (change)="draft.change({ verifyTls: $any($event.target).checked })" />
        </label>
        <label class="row">
          <span class="row-text"><span class="row-label">Encode the URL</span><span class="row-hint">Percent-encodes characters that a URL cannot hold</span></span>
          <input type="checkbox" class="switch" [checked]="values().encodeUrl" (change)="draft.change({ encodeUrl: $any($event.target).checked })" />
        </label>
        <div class="row">
          <span class="row-text"><span class="row-label">HTTP version</span></span>
          <select class="text-input" [value]="values().httpVersion" (change)="draft.change({ httpVersion: $any($event.target).value })">
            <option value="auto" [selected]="values().httpVersion === 'auto'">Automatic</option>
            <option value="1.1" [selected]="values().httpVersion === '1.1'">HTTP/1.1</option>
            <option value="2" [selected]="values().httpVersion === '2'">HTTP/2</option>
          </select>
        </div>
        <div class="row">
          <span class="row-text"><span class="row-label">User-Agent</span><span class="row-hint">Empty sends Rivet's</span></span>
          <input class="text-input monospace" [value]="values().userAgent" placeholder="Rivet/1.0" (change)="draft.change({ userAgent: $any($event.target).value })" />
        </div>
        <label class="row">
          <span class="row-text"><span class="row-label">Send Cache-Control: no-cache</span></span>
          <input type="checkbox" class="switch" [checked]="values().sendNoCache" (change)="draft.change({ sendNoCache: $any($event.target).checked })" />
        </label>
      </div>
    </section>
    <section>
      <h3 class="card-title">Responses</h3>
      <div class="card">
        <div class="row">
          <span class="row-text"><span class="row-label">Display limit</span><span class="row-hint">A larger body shows in part, with "Open anyway"</span></span>
          <app-number-field [value]="megabytes(values().displayLimitBytes)" [minimum]="1" [maximum]="2048" unit="MB" label="Display limit" (changed)="draft.change({ displayLimitBytes: $event * mega })" />
        </div>
        <div class="row">
          <span class="row-text"><span class="row-label">Body limit</span><span class="row-hint">Stops reading a body past this size. 0 reads it all</span></span>
          <app-number-field [value]="megabytes(values().bodyLimitBytes)" [maximum]="65536" unit="MB" label="Body limit" (changed)="draft.change({ bodyLimitBytes: $event * mega })" />
        </div>
      </div>
    </section>
    <section>
      <h3 class="card-title">OAuth 2</h3>
      <div class="card">
        <label class="row">
          <span class="row-text"><span class="row-label">Sign in through the system browser</span><span class="row-hint">Off asks you to paste the address the provider sends back</span></span>
          <input type="checkbox" class="switch" [checked]="values().oauthSystemBrowser" (change)="draft.change({ oauthSystemBrowser: $any($event.target).checked })" />
        </label>
      </div>
    </section>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class RequestSettingsPage {
  protected readonly mega = MEGABYTE;
  protected readonly draft = new SettingsDraft<RequestSettings>(DEFAULTS, () => Network.RequestSettings(), async (values) => {
    await Network.SaveRequestSettings(values);
    return values;
  });
  protected readonly values = this.draft.values;

  protected megabytes(bytes: number): number {
    return Math.round(bytes / MEGABYTE);
  }
}
