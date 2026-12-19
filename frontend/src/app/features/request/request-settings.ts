import { Component, computed, input, output, signal } from '@angular/core';
import type { Request, RequestSettings } from '@backend/domain';
import { IconButton } from '@shared/icon-button';

/** The per-request settings: redirects, timeout, URL encoding and tags. */
@Component({
  selector: 'app-request-settings',
  imports: [IconButton],
  template: `
    <div class="rows">
      <label class="row" [class.changed]="settings().followRedirects !== null">
        <span>Follow redirects</span>
        <select [value]="choice(settings().followRedirects)" (change)="setChoice('followRedirects', $any($event.target).value)">
          <option value="default">Default</option><option value="yes">Yes</option><option value="no">No</option>
        </select>
      </label>
      <label class="row" [class.changed]="settings().maximumRedirects !== null">
        <span>Maximum redirects</span>
        <input type="number" min="0" max="100" [value]="settings().maximumRedirects ?? ''" placeholder="Default" (input)="setNumber('maximumRedirects', $any($event.target).value)" />
      </label>
      <label class="row" [class.changed]="settings().timeoutMilliseconds !== null">
        <span>Timeout (ms)</span>
        <input type="number" min="0" [value]="settings().timeoutMilliseconds ?? ''" placeholder="Default" (input)="setNumber('timeoutMilliseconds', $any($event.target).value)" />
      </label>
      <label class="row" [class.changed]="settings().encodeUrl !== null">
        <span>Encode the URL</span>
        <select [value]="choice(settings().encodeUrl)" (change)="setChoice('encodeUrl', $any($event.target).value)">
          <option value="default">Default</option><option value="yes">Yes</option><option value="no">No, send it as typed</option>
        </select>
      </label>
      <label class="row" [class.changed]="settings().forwardAuthorization !== null">
        <span>Keep Authorization on another host</span>
        <select [value]="choice(settings().forwardAuthorization)" (change)="setChoice('forwardAuthorization', $any($event.target).value)">
          <option value="default">Default</option><option value="yes">Yes</option><option value="no">No</option>
        </select>
      </label>
      <div class="row tags">
        <span>Tags</span>
        <span class="chips">
          @for (tag of request().tags ?? []; track tag) {
            <span class="chip">{{ tag }}<app-icon-button icon="close" [size]="10" label="Remove the tag" (pressed)="removeTag(tag)" /></span>
          }
          <input class="tag-input" placeholder="Add a tag" [value]="draftTag()" (input)="draftTag.set($any($event.target).value)" (keydown.enter)="addTag()" />
        </span>
      </div>
    </div>
    @if (changed()) {
      <button class="button ghost small" type="button" (click)="reset()">Reset to the defaults</button>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
      font-size: var(--text-sm);
    }
    .rows {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
    }
    .row {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: var(--space-5);
    }
    .row.changed > span:first-child::after {
      content: ' •';
      color: var(--color-accent);
    }
    select,
    input[type='number'] {
      width: 150px;
      padding: 3px var(--space-3);
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-sm);
      background: var(--color-field);
    }
    .tags {
      align-items: flex-start;
    }
    .chips {
      display: flex;
      flex-wrap: wrap;
      justify-content: flex-end;
      gap: var(--space-2);
      max-width: 220px;
    }
    .tag-input {
      width: 100px;
      padding: 2px var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: 999px;
      background: transparent;
      font-size: var(--text-xs);
    }
  `,
})
export class RequestSettingsPanel {
  readonly request = input.required<Request>();
  readonly requestChange = output<Request>();
  protected readonly draftTag = signal('');
  protected readonly settings = computed(() => this.request().settings);
  protected readonly changed = computed(() => Object.values(this.settings()).some((value) => value !== null));

  protected choice(value: boolean | null): string {
    return value === null ? 'default' : value ? 'yes' : 'no';
  }

  private change(change: Partial<RequestSettings>): void {
    this.requestChange.emit({ ...this.request(), settings: { ...this.settings(), ...change } });
  }

  protected setChoice(key: keyof RequestSettings, value: string): void {
    this.change({ [key]: value === 'default' ? null : value === 'yes' });
  }

  protected setNumber(key: keyof RequestSettings, value: string): void {
    this.change({ [key]: value === '' ? null : Number(value) });
  }

  protected reset(): void {
    this.change({ encodeUrl: null, followRedirects: null, maximumRedirects: null, timeoutMilliseconds: null, forwardAuthorization: null });
  }

  protected addTag(): void {
    const tag = this.draftTag().trim();
    if (!tag || (this.request().tags ?? []).includes(tag)) return;
    this.requestChange.emit({ ...this.request(), tags: [...(this.request().tags ?? []), tag] });
    this.draftTag.set('');
  }

  protected removeTag(tag: string): void {
    this.requestChange.emit({ ...this.request(), tags: (this.request().tags ?? []).filter((entry) => entry !== tag) });
  }
}
