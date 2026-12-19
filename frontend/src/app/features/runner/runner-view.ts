import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Service as Runner, type DataPreview, type PlanItem } from '@backend/features/runner';
import { Service as History } from '@backend/features/history';
import { ItemKind, type Item, type Run, type RunConfiguration, type RunResult, type RunnerFinishedEvent, type RunnerProgressEvent } from '@backend/domain';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { CollectionsStore } from '@core/collections/collections-store';
import { EnvironmentsStore, environmentKey, whereIfNeeded } from '@core/environments/environments-store';
import type { Listed } from '@backend/features/environments';
import { TabsStore, type WorkspaceTab } from '@core/tabs/tabs-store';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { ToastStore } from '@core/notifications/toast-store';
import { formatDuration } from '@core/requests/request-model';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { MethodBadge } from '@shared/method-badge';
import { StatusChip } from '@shared/status-chip';
import { RunnerOrder } from './runner-order';
import { emptyRequest } from '@core/requests/request-model';

const SORT_KEY = 'rivet.runner.sort';

/** A runner tab: the run's configuration on the left, its results on the right. */
@Component({
  selector: 'app-runner-view',
  imports: [Icon, IconButton, MethodBadge, StatusChip, RunnerOrder],
  template: `
    <aside class="configuration">
      <label class="field"><span class="field-label">Run</span>
        <select class="text-input" [value]="scope()" (change)="setScope($any($event.target).value)">
          <option value="">{{ collectionName() }}</option>
          @for (folder of folders(); track folder.relativePath) {
            <option [value]="folder.relativePath" [selected]="folder.relativePath === scope()">{{ collectionName() }} / {{ folder.label }}</option>
          }
        </select>
        <span class="field-hint">{{ planText() }}</span>
      </label>
      <label class="field"><span class="field-label">Environment</span>
        <select class="text-input" [value]="environmentChoice()" (change)="environmentChoice.set($any($event.target).value)">
          <option value="@active">The one in use ({{ environments.active()?.name ?? 'none' }})</option>
          <option value="">No environment</option>
          @for (environment of environments.list(); track environmentKey(environment)) {
            <option [value]="environmentKey(environment)" [selected]="environmentKey(environment) === environmentChoice()">{{ environment.name }}{{ where(environment) }}</option>
          }
        </select>
      </label>
      <div class="pair">
        <label class="field"><span class="field-label">Iterations</span><input class="text-input" type="number" min="1" [value]="iterations()" [disabled]="!!dataFile()" (input)="iterations.set(+$any($event.target).value || 1)" /></label>
        <label class="field"><span class="field-label">Delay between requests</span><span class="unit"><input class="text-input" type="number" min="0" [value]="delay()" (input)="delay.set(+$any($event.target).value || 0)" /><span>ms</span></span></label>
      </div>
      <div class="field"><span class="field-label">Data file</span>
        @if (dataFile(); as data) {
          <div class="data-file"><span class="monospace">{{ data.name }}</span><span class="chip">{{ data.count }} rows</span><app-icon-button icon="close" label="Remove the data file" [size]="12" (pressed)="dataFile.set(undefined)" /></div>
        } @else {
          <button class="button small" type="button" (click)="chooseData()">Choose a CSV or JSON file…</button>
        }
        <span class="field-hint">One iteration per row. Columns become variables.</span>
      </div>
      <div class="field"><span class="field-label">Tags</span>
        <div class="tags">
          @for (tag of includeTags(); track tag) {
            <span class="chip include">{{ tag }}<app-icon-button icon="close" [size]="10" label="Remove" (pressed)="includeTags.set(remove(includeTags(), tag))" /></span>
          }
          @for (tag of excludeTags(); track tag) {
            <span class="chip exclude">not: {{ tag }}<app-icon-button icon="close" [size]="10" label="Remove" (pressed)="excludeTags.set(remove(excludeTags(), tag))" /></span>
          }
          <input class="tag-input" placeholder="tag, or !tag to exclude" (keydown.enter)="addTag($any($event.target))" />
        </div>
      </div>
      <label class="check-row"><span>Stop at the first failure</span><input type="checkbox" class="switch" [checked]="stopOnFailure()" (change)="stopOnFailure.set($any($event.target).checked)" /></label>
      <label class="check-row"><span>Keep the response bodies</span><input type="checkbox" class="switch" [checked]="keepBodies()" (change)="keepBodies.set($any($event.target).checked)" /></label>
      <label class="check-row"><span>Include subfolders</span><input type="checkbox" class="switch" [checked]="includeSubfolders()" (change)="includeSubfolders.set($any($event.target).checked)" /></label>
      <span class="spacer"></span>
      <div class="buttons">
        <button class="button" type="button" (click)="reorderOpen.set(!reorderOpen())"><app-icon name="listBullets" [size]="14" /> Reorder</button>
        @if (running()) {
          <button class="button danger" type="button" (click)="stop()"><app-icon name="stop" [size]="14" /> Stop</button>
        } @else {
          <button class="button primary" type="button" [disabled]="!plan().length" (click)="start()"><app-icon name="play" [size]="14" /> {{ run() ? 'Run again' : 'Run' }}</button>
        }
      </div>
    </aside>
    <section class="results">
      @if (reorderOpen()) {
        <app-runner-order [plan]="plan()" (planChange)="customOrder.set($event)" (saved)="saveOrder($event)" (closed)="reorderOpen.set(false)" />
      } @else if (run(); as run) {
        <div class="summary">
          <app-icon [name]="headlineIcon()" [size]="26" [class]="'state ' + run.state" />
          <strong>{{ headline() }}</strong>
          <span class="muted">{{ run.requestsTotal }} requests · {{ run.testsPassed }} of {{ run.testsPassed + run.testsFailed }} tests passed · {{ duration() }}</span>
          <select class="text-input sort" [value]="sort()" (change)="setSort($any($event.target).value)">
            <option value="order">In order</option>
            <option value="failed">Failed first</option>
          </select>
          <button class="button small" type="button" [disabled]="running()" (click)="reportMenu($event)"><app-icon name="export" [size]="13" /> Save the report</button>
          <app-icon-button icon="history" label="Past runs" (pressed)="pastRuns($event)" />
        </div>
        <div class="bar"><span class="passed" [style.width.%]="passedShare()"></span><span class="failed" [style.width.%]="failedShare()"></span></div>
        <div class="table">
          <div class="head"><span></span><span></span><span>Request</span><span>Status</span><span>Time</span><span>Tests</span><span></span></div>
          @for (group of groups(); track group.iteration) {
            <div class="iteration">Iteration {{ group.iteration + 1 }}{{ group.label ? ' · ' + group.label : '' }}</div>
            @for (result of group.results; track result.position) {
              <div class="row" [class.skipped]="result.outcome === 'skipped'" (click)="toggle(result)">
                <app-icon [name]="outcomeIcon(result)" [size]="16" [class]="'outcome ' + result.outcome" />
                <app-method-badge [method]="result.method" [type]="result.type" />
                <span class="name">{{ result.requestName }}@if (result.redirected) { <app-icon name="redirect" [size]="12" title="The order was changed by a script" />}</span>
                <span>@if (result.status) {<app-status-chip [status]="result.status" [text]="result.statusText" />} @else if (result.outcome === 'error') {<span class="error-text">Error</span>}</span>
                <span class="time">{{ result.status ? formatDuration(result.durationMs) : '' }}</span>
                <span class="tests" [class.failed]="result.testsFailed > 0">{{ result.testsPassed + result.testsFailed ? result.testsPassed + ' / ' + (result.testsPassed + result.testsFailed) : '' }}</span>
                <app-icon [name]="expanded() === key(result) ? 'chevronDown' : 'chevronRight'" [size]="12" />
              </div>
              @if (expanded() === key(result)) {
                <div class="details">
                  @if (result.skippedReason) {
                    <p class="muted">{{ result.skippedReason }}</p>
                  }
                  @if (result.errorMessage) {
                    <p class="error-text">{{ result.errorMessage }}</p>
                  }
                  @for (failure of result.failures ?? []; track $index) {
                    <p class="failure"><span class="monospace">{{ failure.name }}</span>{{ failure.actual ? ' · got ' + failure.actual : '' }}{{ failure.message && !failure.actual ? ' · ' + failure.message : '' }}</p>
                  }
                  @if (result.sendIdentifier) {
                    <button class="link-button" type="button" (click)="openResponse(result)">Open the response</button>
                  }
                </div>
              }
            }
          }
        </div>
      } @else {
        <div class="empty">
          <app-icon name="play" [size]="32" />
          <p>{{ planText() }}</p>
          <p class="muted">Run sends them in order, checks their assertions and tests, and keeps the last {{ 20 }} runs.</p>
        </div>
      }
    </section>
  `,
  styleUrl: './runner-view.css',
})
export class RunnerView {
  readonly tab = input.required<WorkspaceTab>();
  private readonly collections = inject(CollectionsStore);
  protected readonly environments = inject(EnvironmentsStore);
  private readonly tabs = inject(TabsStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly toasts = inject(ToastStore);
  protected readonly formatDuration = formatDuration;

  protected readonly scope = signal('');
  protected readonly environmentChoice = signal('@active');
  protected readonly environmentKey = environmentKey;
  protected readonly iterations = signal(1);
  protected readonly delay = signal(0);
  protected readonly dataFile = signal<DataPreview | undefined>(undefined);
  protected readonly includeTags = signal<string[]>([]);
  protected readonly excludeTags = signal<string[]>([]);
  protected readonly stopOnFailure = signal(false);
  protected readonly keepBodies = signal(true);
  protected readonly includeSubfolders = signal(true);
  protected readonly reorderOpen = signal(false);
  protected readonly customOrder = signal<PlanItem[] | undefined>(undefined);
  protected readonly plan = signal<PlanItem[]>([]);
  protected readonly run = signal<Run | undefined>(undefined);
  protected readonly results = signal<RunResult[]>([]);
  protected readonly running = computed(() => this.run()?.state === 'running');
  protected readonly expanded = signal('');
  protected readonly sort = signal(localStorage.getItem(SORT_KEY) ?? 'order');

  protected readonly collectionName = computed(() => this.collections.name(this.tab().collectionIdentifier));
  protected readonly folders = computed(() => {
    const folders: { relativePath: string; label: string }[] = [];
    const walk = (item: Item, prefix: string) => {
      for (const child of item.children ?? []) {
        if (child.kind !== ItemKind.ItemFolder) continue;
        const label = prefix ? `${prefix} / ${child.name}` : child.name;
        folders.push({ relativePath: child.relativePath, label });
        walk(child, label);
      }
    };
    const root = this.collections.trees()[this.tab().collectionIdentifier];
    if (root) walk(root, '');
    return folders;
  });
  protected readonly planText = computed(() => {
    const enabled = this.plan().filter((item) => item.enabled && !item.skipReason).length;
    const custom = this.customOrder() ? 'in a custom order' : 'in the order of the sidebar';
    return `${enabled} ${enabled === 1 ? 'request' : 'requests'}, ${custom}`;
  });
  protected readonly headline = computed(() => {
    const run = this.run();
    if (!run) return '';
    if (run.state === 'running') return 'Running…';
    if (run.state === 'stopped') return 'Stopped';
    if (run.testsFailed) return run.testsFailed === 1 ? '1 test failed' : `${run.testsFailed} tests failed`;
    if (run.requestsFailed) return run.requestsFailed === 1 ? '1 request failed' : `${run.requestsFailed} requests failed`;
    return run.testsPassed ? 'All tests passed' : 'All requests sent';
  });
  protected readonly headlineIcon = computed(() => {
    const state = this.run()?.state;
    return state === 'running' ? 'hourglass' : state === 'passed' ? 'passed' : state === 'stopped' ? 'stop' : 'failed';
  });
  protected readonly duration = computed(() => formatDuration(this.run()?.durationMs || 0));
  protected readonly passedShare = computed(() => {
    const run = this.run();
    const total = (run?.testsPassed ?? 0) + (run?.testsFailed ?? 0);
    return total ? ((run?.testsPassed ?? 0) / total) * 100 : this.results().length ? 100 : 0;
  });
  protected readonly failedShare = computed(() => {
    const run = this.run();
    const total = (run?.testsPassed ?? 0) + (run?.testsFailed ?? 0);
    return total ? ((run?.testsFailed ?? 0) / total) * 100 : 0;
  });
  protected readonly groups = computed(() => {
    const byIteration = new Map<number, RunResult[]>();
    for (const result of this.results()) {
      byIteration.set(result.iteration, [...(byIteration.get(result.iteration) ?? []), result]);
    }
    return [...byIteration.entries()].map(([iteration, results]) => {
      const sorted = this.sort() === 'failed' ? [...results].sort((left, right) => rank(left) - rank(right)) : results;
      return { iteration, label: rowLabel(results[0]?.dataRow ?? '', iteration), results: sorted };
    });
  });

  constructor() {
    effect(() => {
      const tab = this.tab();
      untracked(() => {
        this.scope.set(tab.relativePath);
        if (tab.viewState.runIdentifier) void this.load(tab.viewState.runIdentifier);
      });
    });
    effect(() => {
      const configuration = this.configuration();
      void Runner.Plan(configuration).then((plan) => this.plan.set(plan ?? []), () => this.plan.set([]));
    });
    onRuntimeEvent<RunnerProgressEvent>('runner:progress', (event) => {
      if (event.runIdentifier !== this.run()?.identifier) return;
      this.results.update((results) => [...results.filter((result) => !(result.iteration === event.result.iteration && result.position === event.result.position)), event.result]);
      const result = event.result;
      this.run.update((run) =>
        run
          ? {
              ...run,
              requestsTotal: run.requestsTotal + (result.outcome === 'skipped' ? 0 : 1),
              requestsFailed: run.requestsFailed + (result.outcome === 'failed' || result.outcome === 'error' ? 1 : 0),
              testsPassed: run.testsPassed + result.testsPassed,
              testsFailed: run.testsFailed + result.testsFailed,
              durationMs: Date.now() - new Date(run.startedAt).getTime(),
            }
          : run,
      );
    });
    onRuntimeEvent<RunnerFinishedEvent>('runner:finished', (event) => {
      if (event.run.identifier === this.run()?.identifier) void this.load(event.run.identifier);
    });
  }

  protected where(environment: Listed): string {
    const where = whereIfNeeded(environment, this.environments.list());
    return where ? ` (${where})` : '';
  }

  protected configuration(): RunConfiguration {
    const choice = this.environmentChoice();
    const chosen = this.environments.list().find((environment) => environmentKey(environment) === choice);
    return {
      collectionIdentifier: this.tab().collectionIdentifier,
      scopePath: this.scope(),
      environmentName: chosen?.name ?? '',
      environmentCollection: chosen?.collectionIdentifier ?? '',
      useActiveEnvironment: choice === '@active',
      iterations: this.iterations(),
      delayMilliseconds: this.delay(),
      dataFile: this.dataFile()?.path ?? '',
      includeTags: this.includeTags(),
      excludeTags: this.excludeTags(),
      stopOnFailure: this.stopOnFailure(),
      keepBodies: this.keepBodies(),
      includeSubfolders: this.includeSubfolders(),
      order: (this.customOrder() ?? []).map((item) => ({ relativePath: item.relativePath, enabled: item.enabled })),
    };
  }

  private async load(runIdentifier: string): Promise<void> {
    try {
      this.run.set(await Runner.Run(runIdentifier));
      this.results.set((await Runner.Results(runIdentifier)) ?? []);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected setScope(scope: string): void {
    this.scope.set(scope);
    this.customOrder.set(undefined);
  }

  protected async chooseData(): Promise<void> {
    try {
      const preview = await Runner.ChooseDataFile();
      if (preview) {
        this.dataFile.set(preview);
        this.iterations.set(Math.max(1, preview.count));
      }
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected addTag(input: HTMLInputElement): void {
    const text = input.value.trim();
    input.value = '';
    if (!text) return;
    if (text.startsWith('!')) this.excludeTags.update((tags) => [...new Set([...tags, text.slice(1).trim()])]);
    else this.includeTags.update((tags) => [...new Set([...tags, text])]);
  }

  protected remove(list: string[], tag: string): string[] {
    return list.filter((entry) => entry !== tag);
  }

  protected async start(): Promise<void> {
    try {
      const run = await Runner.Start(this.configuration());
      this.results.set([]);
      this.run.set(run);
      this.reorderOpen.set(false);
      this.tabs.setViewState(this.tab().identifier, { runIdentifier: run.identifier });
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected stop(): void {
    const run = this.run();
    if (run) void Runner.Stop(run.identifier);
  }

  protected async saveOrder(items: PlanItem[]): Promise<void> {
    await Runner.SaveOrder(this.tab().collectionIdentifier, this.scope(), items.map((item) => ({ relativePath: item.relativePath, enabled: item.enabled })));
    this.customOrder.set(items);
    this.toasts.show('The order is saved for this folder.', 'success');
  }

  protected setSort(sort: string): void {
    this.sort.set(sort);
    localStorage.setItem(SORT_KEY, sort);
  }

  protected key(result: RunResult): string {
    return `${result.iteration}:${result.position}`;
  }

  protected toggle(result: RunResult): void {
    this.expanded.set(this.expanded() === this.key(result) ? '' : this.key(result));
  }

  protected outcomeIcon(result: RunResult): 'passed' | 'failed' | 'prohibit' | 'warningCircle' {
    return result.outcome === 'passed' ? 'passed' : result.outcome === 'skipped' ? 'prohibit' : result.outcome === 'error' ? 'warningCircle' : 'failed';
  }

  protected reportMenu(event: MouseEvent): void {
    const run = this.run();
    if (!run) return;
    const save = async (format: string) => {
      try {
        const path = await Runner.SaveReport(run.identifier, format);
        if (path) this.toasts.show(`Saved to ${path}`, 'success');
      } catch (error) {
        this.toasts.showFailure(error);
      }
    };
    this.menus.openBelow(event, [
      { label: 'HTML, one file', icon: 'globe', run: () => void save('html') },
      { label: 'JUnit XML, for CI tools', icon: 'fileCode', run: () => void save('junit') },
      { label: 'JSON, every result', icon: 'braces', run: () => void save('json') },
    ]);
  }

  protected async pastRuns(event: MouseEvent): Promise<void> {
    const anchor = event.currentTarget as HTMLElement;
    const runs = (await Runner.Runs(this.tab().collectionIdentifier)) ?? [];
    this.menus.openUnder(
      anchor,
      runs.map((run) => ({ label: `${new Date(run.startedAt).toLocaleString()} · ${run.state}`, hint: `${run.testsPassed}/${run.testsPassed + run.testsFailed}`, run: () => void this.load(run.identifier) })),
    );
  }

  protected async openResponse(result: RunResult): Promise<void> {
    try {
      const entry = await History.Read(result.sendIdentifier);
      const request = { ...emptyRequest(result.requestName), method: entry.result.request.method, url: entry.result.request.url };
      this.tabs.openHistory(result.sendIdentifier, request, result.sendIdentifier);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}

function rank(result: RunResult): number {
  return result.outcome === 'failed' || result.outcome === 'error' ? 0 : result.outcome === 'passed' ? 1 : 2;
}

function rowLabel(dataRow: string, iteration: number): string {
  if (!dataRow) return '';
  try {
    const row = JSON.parse(dataRow) as Record<string, unknown>;
    const first = Object.entries(row)[0];
    return first ? `Row ${iteration + 1} · ${first[0]} ${String(first[1])}` : '';
  } catch {
    return '';
  }
}
