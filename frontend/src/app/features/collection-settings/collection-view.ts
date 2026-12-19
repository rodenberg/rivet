import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { Service as Collections } from '@backend/features/collections';
import { Service as Runner } from '@backend/features/runner';
import { Service as Network } from '@backend/features/network';
import { AuthMode, RequestType, ScriptFlow, type Collection, type Run } from '@backend/domain';
import { CollectionsStore } from '@core/collections/collections-store';
import { EnvironmentsStore, environmentColor } from '@core/environments/environments-store';
import { TabsStore, type WorkspaceTab } from '@core/tabs/tabs-store';
import { ToastStore } from '@core/notifications/toast-store';
import { AUTH_MODE_LABELS } from '@core/requests/request-model';
import { TabStrip, type TabDefinition } from '@shared/tab-strip';
import { DocsView } from '@shared/docs-markdown';
import { DocsEditor } from '@shared/docs-editor';
import { Icon } from '@shared/icon';
import { copyText } from '@shared/clipboard';
import { CollectionActions } from '@features/sidebar/collection-actions';
import { DefaultsEditor, normalizeDefaults } from './defaults-editor';
import { ClientCertificatesTable } from './client-certificates-table';

/** A collection tab: what every request inherits, and its settings. */
@Component({
  selector: 'app-collection-view',
  imports: [TabStrip, DocsView, DocsEditor, Icon, DefaultsEditor, ClientCertificatesTable],
  host: { '(document:keydown)': 'saveShortcut($event)' },
  template: `
    <header>
      <app-icon name="stack" [size]="22" />
      <div class="title">
        <h2>{{ name() }}</h2>
        <button type="button" class="path" (click)="copyPath()" title="Copy the path">{{ summary()?.path }}</button>
      </div>
      <span class="muted counts">{{ summary()?.requestCount ?? 0 }} requests</span>
      <span class="spacer"></span>
      <button class="button small" type="button" (click)="collections.revealInFinder(tab().collectionIdentifier)">Show in Finder</button>
      <button class="button small" type="button" (click)="actions.exportCollection(tab().collectionIdentifier)">Export</button>
      <button class="button small" type="button" (click)="actions.run(tab().collectionIdentifier)">Run</button>
      <button class="button primary small" type="button" [disabled]="!dirty() || saving()" (click)="save()">{{ dirty() ? 'Save' : 'Saved' }}</button>
    </header>
    <app-tab-strip [tabs]="sections" [selected]="section()" (selectedChange)="tabs.setViewState(tab().identifier, { section: $event })" />
    <div class="content">
      @if (draft(); as draft) {
        @switch (section()) {
          @case ('overview') {
            <div class="overview">
              <section class="docs">
                <div class="section-head"><h3>Documentation</h3><button class="link-button" type="button" (click)="tabs.setViewState(tab().identifier, { section: 'docs' })">Edit</button></div>
                @if (draft.defaults.docs.trim()) {
                  <app-docs-view [source]="draft.defaults.docs" />
                } @else {
                  <p class="muted">No documentation yet.</p>
                }
              </section>
              <div class="cards">
                <section class="card">
                  <h3>Every request inherits</h3>
                  <p>Auth: {{ authLabel() }}</p>
                  <p>{{ draft.defaults.headers?.length ?? 0 }} headers, {{ draft.defaults.variables.beforeRequest?.length ?? 0 }} variables</p>
                  <p>Scripts: {{ hasScripts() ? 'yes, ' + draft.scriptFlow : 'none' }}</p>
                </section>
                <section class="card">
                  <h3>Last run</h3>
                  @if (lastRun(); as run) {
                    <p>{{ run.state }} · {{ run.testsPassed }} of {{ run.testsPassed + run.testsFailed }} tests passed</p>
                    <p class="muted">{{ when(run.startedAt) }}</p>
                    <button class="link-button" type="button" (click)="openRun(run)">Open the results</button>
                  } @else {
                    <p class="muted">Never run.</p>
                  }
                </section>
              </div>
            </div>
          }
          @case ('docs') {
            <app-docs-editor [value]="draft.defaults.docs" (valueChange)="setDefaults({ ...draft.defaults, docs: $event })" />
          }
          @case ('presets') {
            <div class="form-grid narrow">
              <label class="field"><span class="field-label">Type of new requests</span>
                <select class="text-input" [value]="draft.presets.requestType || 'http'" (change)="update({ presets: { ...draft.presets, requestType: $any($event.target).value } })">
                  <option value="http">HTTP</option>
                  <option value="graphql">GraphQL</option>
                </select>
              </label>
              <label class="field"><span class="field-label">Base URL of new requests</span><input class="text-input monospace" [value]="draft.presets.baseUrl" placeholder="{{ '{{baseUrl}}' }}" (input)="update({ presets: { ...draft.presets, baseUrl: $any($event.target).value } })" /></label>
              @if (ownEnvironments().length) {
              <label class="field"><span class="field-label">Default environment</span>
                <select class="text-input" [value]="draft.defaultEnvironment" (change)="update({ defaultEnvironment: $any($event.target).value })">
                  <option value="">None</option>
                  @for (environment of ownEnvironments(); track environment.name) {
                    <option [value]="environment.name" [selected]="environment.name === draft.defaultEnvironment">{{ environment.name }}</option>
                  }
                </select>
                <span class="field-hint">Used until someone picks one in the title bar.</span>
              </label>
              }
              <label class="field"><span class="field-label">Script order</span>
                <select class="text-input" [value]="draft.scriptFlow" (change)="update({ scriptFlow: $any($event.target).value })">
                  <option value="sandwich">Sandwich: collection, folders, request, then back out</option>
                  <option value="sequential">Sequential: collection, folders, request each time</option>
                </select>
              </label>
              <label class="check-row wide"><span>Keep this collection out of the history</span><input type="checkbox" class="switch" [checked]="summary()?.historyExcluded" (change)="setHistoryExcluded($any($event.target).checked)" /></label>
              <label class="check-row wide"><span>Run the scripts of this collection</span><input type="checkbox" class="switch" [checked]="summary()?.scriptsAllowed !== false" (change)="collections.setScriptsAllowed(tab().collectionIdentifier, $any($event.target).checked)" /></label>
            </div>
          }
          @case ('proxy') {
            <div class="form-grid narrow">
              <label class="field wide"><span class="field-label">Proxy</span>
                <select class="text-input" [value]="draft.proxy?.mode ?? 'inherit'" (change)="setProxy({ mode: $any($event.target).value })">
                  <option value="inherit">Inherit the app setting</option>
                  <option value="off">No proxy</option>
                  <option value="manual">A proxy for this collection</option>
                </select>
              </label>
              @if (draft.proxy?.mode === 'manual') {
                <label class="field"><span class="field-label">Protocol</span>
                  <select class="text-input" [value]="draft.proxy?.protocol ?? 'http'" (change)="setProxy({ protocol: $any($event.target).value })">
                    <option value="http">HTTP</option><option value="https">HTTPS</option><option value="socks4">SOCKS4</option><option value="socks5">SOCKS5</option>
                  </select>
                </label>
                <label class="field"><span class="field-label">Host</span><input class="text-input monospace" [value]="draft.proxy?.host ?? ''" (input)="setProxy({ host: $any($event.target).value })" /></label>
                <label class="field"><span class="field-label">Port</span><input class="text-input" type="number" [value]="draft.proxy?.port || ''" (input)="setProxy({ port: +$any($event.target).value })" /></label>
                <label class="field"><span class="field-label">Username</span><input class="text-input" [value]="draft.proxy?.username ?? ''" (input)="setProxy({ username: $any($event.target).value })" /></label>
                <label class="field"><span class="field-label">Password</span><input class="text-input" type="password" placeholder="Kept in the Keychain" (change)="setProxyPassword($any($event.target).value)" /></label>
                <label class="field wide"><span class="field-label">Bypass</span><input class="text-input monospace" [value]="draft.proxy?.bypass ?? ''" placeholder="localhost, *.internal" (input)="setProxy({ bypass: $any($event.target).value })" /></label>
              }
            </div>
          }
          @case ('certificates') {
            <p class="hint">Client certificates for hosts this collection calls. They win over the app's for a matching host. Paths inside the collection are stored relative to it.</p>
            <app-client-certificates-table [certificates]="draft.clientCertificates ?? []" (certificatesChange)="update({ clientCertificates: $event })" />
          }
          @default {
            <app-defaults-editor [defaults]="draft.defaults" [section]="section()" [collectionIdentifier]="tab().collectionIdentifier" (defaultsChange)="setDefaults($event)" />
          }
        }
      } @else {
        <p class="muted">Loading…</p>
      }
    </div>
  `,
  styleUrl: './settings-view.css',
})
export class CollectionView {
  readonly tab = input.required<WorkspaceTab>();
  protected readonly collections = inject(CollectionsStore);
  private readonly environments = inject(EnvironmentsStore);
  /** The environments whose files are in this collection's folder. */
  protected readonly ownEnvironments = computed(() => this.environments.list().filter((environment) => environment.collectionIdentifier === this.tab().collectionIdentifier));
  protected readonly tabs = inject(TabsStore);
  protected readonly actions = inject(CollectionActions);
  private readonly toasts = inject(ToastStore);

  protected readonly sections: TabDefinition[] = [
    { identifier: 'overview', label: 'Overview' },
    { identifier: 'headers', label: 'Headers' },
    { identifier: 'auth', label: 'Auth' },
    { identifier: 'vars', label: 'Vars' },
    { identifier: 'script', label: 'Script' },
    { identifier: 'tests', label: 'Tests' },
    { identifier: 'docs', label: 'Docs' },
    { identifier: 'presets', label: 'Presets' },
    { identifier: 'proxy', label: 'Proxy' },
    { identifier: 'certificates', label: 'Certificates' },
  ];
  protected readonly section = computed(() => this.tab().viewState.section ?? 'overview');
  protected readonly saved = signal<Collection | undefined>(undefined);
  protected readonly draft = signal<Collection | undefined>(undefined);
  protected readonly saving = signal(false);
  protected readonly lastRun = signal<Run | undefined>(undefined);
  protected readonly summary = computed(() => this.collections.summary(this.tab().collectionIdentifier));
  protected readonly name = computed(() => this.draft()?.name ?? this.summary()?.name ?? '');
  private readonly pendingProxyPassword = signal<string | undefined>(undefined);
  protected readonly dirty = computed(() => this.pendingProxyPassword() !== undefined || JSON.stringify(this.draft()) !== JSON.stringify(this.saved()));
  protected readonly authLabel = computed(() => AUTH_MODE_LABELS[this.draft()?.defaults.auth.mode ?? AuthMode.AuthNone] ?? 'None');
  protected readonly hasScripts = computed(() => {
    const scripts = this.draft()?.defaults.scripts;
    return !!scripts && !!(scripts.beforeRequest || scripts.afterResponse || scripts.tests);
  });

  constructor() {
    effect(() => {
      const identifier = this.tab().collectionIdentifier;
      void this.load(identifier);
      void Runner.Runs(identifier).then((runs) => this.lastRun.set((runs ?? [])[0]));
    });
  }

  private async load(identifier: string): Promise<void> {
    try {
      const collection = await Collections.ReadCollection(identifier);
      const normalized: Collection = {
        ...collection,
        defaults: normalizeDefaults(collection.defaults),
        presets: collection.presets ?? { requestType: RequestType.RequestHTTP, baseUrl: '' },
        scriptFlow: collection.scriptFlow || ScriptFlow.ScriptFlowSandwich,
        clientCertificates: collection.clientCertificates ?? [],
        ignore: collection.ignore ?? [],
      };
      if (normalized.defaults.auth.mode === AuthMode.AuthInherit) normalized.defaults.auth = { ...normalized.defaults.auth, mode: AuthMode.AuthNone };
      this.saved.set(structuredClone(normalized));
      this.draft.set(normalized);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected update(change: Partial<Collection>): void {
    this.draft.update((draft) => (draft ? { ...draft, ...change } : draft));
  }

  protected setDefaults(defaults: Collection['defaults']): void {
    this.update({ defaults });
  }

  protected setProxy(change: Partial<NonNullable<Collection['proxy']>>): void {
    const current = this.draft()?.proxy ?? { mode: 'inherit', protocol: 'http', host: '', port: 0, username: '', bypass: '' };
    this.update({ proxy: { ...current, ...change } });
  }

  protected setProxyPassword(password: string): void {
    this.pendingProxyPassword.set(password);
  }

  protected async setHistoryExcluded(excluded: boolean): Promise<void> {
    await Collections.SetHistoryExcluded(this.tab().collectionIdentifier, excluded);
  }

  protected async save(): Promise<void> {
    const draft = this.draft();
    if (!draft) return;
    this.saving.set(true);
    try {
      await Collections.SaveCollection(this.tab().collectionIdentifier, draft);
      const password = this.pendingProxyPassword();
      if (password !== undefined) {
        await Network.SaveCollectionProxyPassword(this.tab().collectionIdentifier, password);
        this.pendingProxyPassword.set(undefined);
      }
      this.saved.set(structuredClone(draft));
      this.toasts.show('Saved.', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    } finally {
      this.saving.set(false);
    }
  }

  protected saveShortcut(event: KeyboardEvent): void {
    if ((event.metaKey || event.ctrlKey) && event.key === 's' && this.tabs.focusedIdentifier() === this.tab().identifier) {
      event.preventDefault();
      event.stopPropagation();
      void this.save();
    }
  }

  protected async copyPath(): Promise<void> {
    await copyText(this.summary()?.path ?? '');
    this.toasts.show('The path is copied.', 'success');
  }

  protected color(value: string): string {
    return environmentColor(value);
  }

  protected when(value: string): string {
    return new Date(value).toLocaleString();
  }

  protected openRun(run: Run): void {
    this.tabs.openSettingsTab('runner', run.collectionIdentifier, run.scopePath, { runIdentifier: run.identifier });
  }
}
