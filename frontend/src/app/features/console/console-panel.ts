import { Component, computed, inject, signal } from '@angular/core';
import type { ConsoleEntry } from '@backend/domain';
import { ConsoleStore } from '@core/sending/console-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { formatBytes, formatDuration, statusTone } from '@core/requests/request-model';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { IconButton } from '@shared/icon-button';
import { MethodBadge } from '@shared/method-badge';

type View = 'console' | 'network';
type Level = 'all' | 'errors' | 'warnings' | 'logs';

/** The bottom panel: the console and the network log. */
@Component({
  selector: 'app-console-panel',
  imports: [SegmentedControl, IconButton, MethodBadge],
  template: `
    <div class="head">
      <app-segmented-control [options]="views" [value]="view()" (valueChange)="view.set($event)" />
      <select class="level" [value]="level()" (change)="level.set($any($event.target).value)" aria-label="Level">
        <option value="all">All levels</option>
        <option value="errors">Errors</option>
        <option value="warnings">Warnings and errors</option>
        <option value="logs">Logs</option>
      </select>
      <input class="filter" placeholder="Filter" [value]="filter()" (input)="filter.set($any($event.target).value)" />
      <span class="spacer"></span>
      <label class="check-row small"><input type="checkbox" [checked]="panels.consoleNewestFirst()" (change)="panels.setNewestFirst($any($event.target).checked)" /> Newest first</label>
      <app-icon-button icon="broom" label="Clear" [size]="14" (pressed)="store.clear()" />
      <app-icon-button icon="close" label="Close (Cmd+J)" [size]="14" (pressed)="panels.toggleConsole()" />
    </div>
    <div class="lines">
      @for (entry of entries(); track $index) {
        <div class="line" [attr.data-level]="entry.level">
          <span class="time">{{ time(entry.at) }}</span>
          @if (entry.level === 'request') {
            <span class="message">
              <app-method-badge [method]="entry.method" />
              <span class="url">{{ entry.url }}</span>
              <span class="status" [attr.data-tone]="tone(entry.status)">{{ entry.status || 'ERR' }}</span>
              <span class="muted">{{ duration(entry.durationMs) }} · {{ size(entry.size) }}</span>
              @if (entry.label && entry.label !== 'main') {
                <span class="muted">({{ entry.label }})</span>
              }
            </span>
          } @else {
            <span class="message">{{ entry.text }}</span>
          }
          <span class="source">{{ entry.source }}</span>
        </div>
      } @empty {
        <p class="empty">Nothing yet. Sends, script output, warnings and test summaries show here.</p>
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      min-height: 0;
      height: 100%;
      border-top: 1px solid var(--color-border);
      background: var(--color-background);
    }
    .head {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      padding: var(--space-3) var(--space-5);
      border-bottom: 1px solid var(--color-border);
    }
    .level,
    .filter {
      height: 26px;
      padding: 0 var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-field);
      font-size: var(--text-sm);
    }
    .filter {
      width: 200px;
    }
    .small {
      gap: var(--space-2);
      font-size: var(--text-xs);
    }
    .lines {
      flex: 1;
      min-height: 0;
      overflow: auto;
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      user-select: text;
    }
    .line {
      display: grid;
      grid-template-columns: 80px minmax(0, 1fr) max-content;
      gap: var(--space-5);
      padding: var(--space-2) var(--space-5);
      border-bottom: 1px solid var(--color-border);
    }
    .line[data-level='error'] {
      background: color-mix(in srgb, var(--color-danger) 8%, transparent);
      color: var(--color-danger);
    }
    .line[data-level='warn'] {
      background: color-mix(in srgb, var(--color-warning) 8%, transparent);
      color: var(--color-warning);
    }
    .line[data-level='test'] {
      color: var(--color-success);
    }
    .time,
    .source {
      color: var(--color-text-subtle);
    }
    .message {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: var(--space-4);
      white-space: pre-wrap;
      word-break: break-word;
    }
    .url {
      color: var(--color-text-strong);
      word-break: break-all;
    }
    .status[data-tone='success'] {
      color: var(--color-success);
    }
    .status[data-tone='warning'] {
      color: var(--color-warning);
    }
    .status[data-tone='danger'] {
      color: var(--color-danger);
    }
    .empty {
      padding: var(--space-5);
      color: var(--color-text-subtle);
      font-family: var(--font-sans);
    }
  `,
})
export class ConsolePanel {
  protected readonly store = inject(ConsoleStore);
  protected readonly panels = inject(PanelsStore);
  protected readonly views: SegmentOption<View>[] = [
    { value: 'console', label: 'Console' },
    { value: 'network', label: 'Network' },
  ];
  protected readonly view = signal<View>('console');
  protected readonly level = signal<Level>('all');
  protected readonly filter = signal('');
  protected readonly duration = formatDuration;
  protected readonly size = formatBytes;

  protected readonly entries = computed<ConsoleEntry[]>(() => {
    const needle = this.filter().toLowerCase();
    const levels: Record<Level, (entry: ConsoleEntry) => boolean> = {
      all: () => true,
      errors: (entry) => entry.level === 'error',
      warnings: (entry) => entry.level === 'error' || entry.level === 'warn',
      logs: (entry) => ['log', 'info'].includes(entry.level),
    };
    const entries = this.store
      .entries()
      .filter((entry) => (this.view() === 'network' ? entry.level === 'request' : true))
      .filter(levels[this.level()])
      .filter((entry) => !needle || `${entry.text} ${entry.url} ${entry.source}`.toLowerCase().includes(needle));
    return this.panels.consoleNewestFirst() ? [...entries].reverse() : entries;
  });

  protected time(value: string): string {
    return new Date(value).toLocaleTimeString();
  }

  protected tone(status: number): string {
    return statusTone(status);
  }
}
