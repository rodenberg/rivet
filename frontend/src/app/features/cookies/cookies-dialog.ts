import { Component, computed, effect, inject, signal } from '@angular/core';
import { Service as Cookies, type DomainSummary } from '@backend/features/cookies';
import type { Cookie } from '@backend/domain';
import { PanelsStore } from '@core/workspace/panels-store';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { ToastStore } from '@core/notifications/toast-store';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { DialogFrame } from '@shared/dialog-frame';
import { IconButton } from '@shared/icon-button';
import { Icon } from '@shared/icon';

/** The cookie jar: domains on the left, their cookies on the right. */
@Component({
  selector: 'app-cookies-dialog',
  imports: [DialogFrame, IconButton, Icon],
  template: `
    <app-dialog-frame title="Cookies" [width]="980" (closed)="panels.cookiesOpen.set(false)">
      <div class="layout">
        <nav>
          <input class="text-input" placeholder="Search the domains" [value]="search()" (input)="search.set($any($event.target).value)" />
          @for (entry of shownDomains(); track entry.domain) {
            <button type="button" class="domain" [class.selected]="entry.domain === selected()" (click)="selected.set(entry.domain)">
              <span>{{ entry.domain }}</span><span class="count">{{ entry.count }}</span>
            </button>
          } @empty {
            <p class="muted">The jar is empty.</p>
          }
        </nav>
        <section>
          @if (selected()) {
            <div class="toolbar">
              <strong>{{ selected() }}</strong>
              <span class="spacer"></span>
              <button class="button small" type="button" (click)="add()"><app-icon name="plus" [size]="12" /> Add a cookie</button>
              <button class="button small danger" type="button" (click)="deleteDomain()">Delete all of this domain</button>
            </div>
            <div class="table">
              <span class="head">Name</span><span class="head">Value</span><span class="head">Path</span><span class="head">Expires</span><span class="head">Secure</span><span class="head">HttpOnly</span><span class="head">SameSite</span><span class="head"></span>
              @for (cookie of cookies(); track cookie.name + cookie.path; let index = $index) {
                <input class="cell" [value]="cookie.name" (change)="edit(cookie, { name: $any($event.target).value })" />
                <input class="cell masked" [class.revealed]="hovered() === index" (mouseenter)="hovered.set(index)" (mouseleave)="hovered.set(-1)" [value]="cookie.value" (change)="edit(cookie, { value: $any($event.target).value })" />
                <input class="cell" [value]="cookie.path" (change)="edit(cookie, { path: $any($event.target).value })" />
                <input class="cell" type="datetime-local" [value]="local(cookie.expiresAt)" (change)="setExpiry(cookie, $any($event.target).value)" title="Empty for a session cookie" />
                <span class="cell center"><input type="checkbox" [checked]="cookie.secure" (change)="edit(cookie, { secure: $any($event.target).checked })" /></span>
                <span class="cell center"><input type="checkbox" [checked]="cookie.httpOnly" (change)="edit(cookie, { httpOnly: $any($event.target).checked })" /></span>
                <select class="cell" [value]="cookie.sameSite" (change)="edit(cookie, { sameSite: $any($event.target).value })"><option value=""></option><option>Lax</option><option>Strict</option><option>None</option></select>
                <app-icon-button icon="trash" label="Delete the cookie" [size]="14" (pressed)="remove(cookie)" />
              }
            </div>
          } @else {
            <p class="muted">Choose a domain.</p>
          }
        </section>
      </div>
      <div dialog-footer>
        <span class="footer-note"><app-icon name="info" [size]="14" /> Cookies are stored in the app database on this computer, like a browser profile.</span>
        <button class="button danger" type="button" (click)="clear()">Delete everything</button>
        <button class="button primary" type="button" (click)="panels.cookiesOpen.set(false)">Done</button>
      </div>
    </app-dialog-frame>
  `,
  styles: `
    .layout {
      display: grid;
      grid-template-columns: 240px minmax(0, 1fr);
      gap: var(--space-6);
      height: 480px;
    }
    nav {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      overflow: auto;
    }
    .domain {
      display: flex;
      justify-content: space-between;
      padding: var(--space-3) var(--space-4);
      border: none;
      border-radius: var(--radius-md);
      background: none;
      color: var(--color-text);
      text-align: left;
      cursor: pointer;
    }
    .domain.selected {
      background: var(--color-selection);
    }
    .count {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
    section {
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
      min-width: 0;
      overflow: auto;
    }
    .toolbar {
      display: flex;
      align-items: center;
      gap: var(--space-4);
    }
    .table {
      display: grid;
      grid-template-columns: 1fr 1.4fr 0.6fr 1.2fr 56px 64px 80px 28px;
      align-items: center;
    }
    .head {
      padding: var(--space-3) var(--space-2);
      border-bottom: 1px solid var(--color-border);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      font-weight: 600;
    }
    .cell {
      min-width: 0;
      height: 34px;
      padding: 0 var(--space-2);
      border: none;
      border-bottom: 1px solid var(--color-border);
      background: transparent;
      font-family: var(--font-mono);
      font-size: var(--text-xs);
    }
    .center {
      display: flex;
      align-items: center;
      justify-content: center;
    }
    .masked:not(.revealed):not(:focus) {
      -webkit-text-security: disc;
    }
    .footer-note {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      margin-right: auto;
      color: var(--color-text-muted);
      font-size: var(--text-sm);
    }
  `,
})
export class CookiesDialog {
  protected readonly panels = inject(PanelsStore);
  private readonly confirmation = inject(ConfirmationStore);
  private readonly toasts = inject(ToastStore);
  protected readonly domains = signal<DomainSummary[]>([]);
  protected readonly cookies = signal<Cookie[]>([]);
  protected readonly selected = signal('');
  protected readonly search = signal('');
  protected readonly hovered = signal(-1);
  protected readonly shownDomains = computed(() => this.domains().filter((entry) => entry.domain.includes(this.search().toLowerCase())));
  private readonly version = signal(0);

  constructor() {
    effect(() => {
      this.version();
      void Cookies.Domains().then((domains) => {
        this.domains.set(domains ?? []);
        if (!this.selected() && domains?.length) this.selected.set(domains[0].domain);
      });
    });
    effect(() => {
      const domain = this.selected();
      this.version();
      if (domain) void Cookies.ForDomain(domain).then((cookies) => this.cookies.set(cookies ?? []));
    });
    onRuntimeEvent('cookies:changed', () => this.version.update((value) => value + 1));
  }

  protected local(value: string | null): string {
    if (!value) return '';
    const date = new Date(value);
    const pad = (number: number) => String(number).padStart(2, '0');
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
  }

  protected async edit(cookie: Cookie, change: Partial<Cookie>): Promise<void> {
    try {
      if (change.name !== undefined || change.path !== undefined) await Cookies.Delete(cookie.domain, cookie.path, cookie.name);
      await Cookies.Save({ ...cookie, ...change });
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected setExpiry(cookie: Cookie, value: string): Promise<void> {
    return this.edit(cookie, { expiresAt: value ? new Date(value).toISOString() : null });
  }

  protected async add(): Promise<void> {
    await Cookies.Save({ domain: this.selected(), hostOnly: true, path: '/', name: `cookie${this.cookies().length + 1}`, value: '', expiresAt: null, secure: false, httpOnly: false, sameSite: '', createdAt: new Date().toISOString() });
  }

  protected async remove(cookie: Cookie): Promise<void> {
    await Cookies.Delete(cookie.domain, cookie.path, cookie.name);
  }

  protected async deleteDomain(): Promise<void> {
    if (await this.confirmation.ask({ title: `Delete the cookies of ${this.selected()}?`, message: 'They are deleted from the jar.', confirmLabel: 'Delete', tone: 'danger' })) {
      await Cookies.DeleteDomain(this.selected());
      this.selected.set('');
    }
  }

  protected async clear(): Promise<void> {
    if (await this.confirmation.ask({ title: 'Delete every cookie?', message: 'The jar is emptied.', confirmLabel: 'Delete everything', tone: 'danger' })) {
      await Cookies.Clear();
      this.selected.set('');
    }
  }
}
