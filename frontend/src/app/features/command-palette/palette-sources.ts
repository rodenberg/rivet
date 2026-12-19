import { inject, Injectable, signal } from '@angular/core';
import { Service as Collections, type SearchResult } from '@backend/features/collections';
import { CollectionsStore } from '@core/collections/collections-store';
import { EnvironmentsStore, environmentKey, whereIfNeeded } from '@core/environments/environments-store';
import { SendStore } from '@core/sending/send-store';
import { CommandRegistry } from '@core/shortcuts/command-registry';
import { TabsStore } from '@core/tabs/tabs-store';
import type { PaletteScope } from '@core/workspace/panels-store';
import type { PaletteEntry } from './palette-entries';

const RECENT_KEY = 'rivet.palette.recent';
const RECENT_LIMIT = 8;

/** Builds the entries of each scope of the palette from the stores. */
@Injectable({ providedIn: 'root' })
export class PaletteSources {
  private readonly collections = inject(CollectionsStore);
  private readonly environments = inject(EnvironmentsStore);
  private readonly commands = inject(CommandRegistry);
  private readonly tabs = inject(TabsStore);
  private readonly sending = inject(SendStore);
  private readonly requests = signal<SearchResult[]>([]);
  readonly recent = signal<string[]>(readRecent());

  /** Reads every request of every open collection, with its URL. */
  async refresh(): Promise<void> {
    try {
      this.requests.set((await Collections.Requests()) ?? []);
    } catch {
      this.requests.set([]);
    }
  }

  /** Remembers a pick, for the empty query. */
  remember(identifier: string): void {
    const list = [identifier, ...this.recent().filter((entry) => entry !== identifier)].slice(0, RECENT_LIMIT);
    this.recent.set(list);
    try {
      localStorage.setItem(RECENT_KEY, JSON.stringify(list));
    } catch {
      // Storage full: the list lasts until the window closes.
    }
  }

  /** The entries of each scope but "all". Read inside a computed, so it tracks the stores. */
  entries(): Record<Exclude<PaletteScope, 'all'>, PaletteEntry[]> {
    const environments = this.environments.list();
    return {
      requests: this.requests().map((request) => {
        const folder = request.relativePath.split('/').slice(0, -1).join(' / ');
        return {
          identifier: `request:${request.collectionIdentifier}:${request.relativePath}`,
          title: request.name,
          detail: [request.collectionName, folder].filter(Boolean).join(' / '),
          group: 'Requests',
          method: request.method,
          requestType: request.type,
          keywords: `${request.url} ${request.relativePath}`,
          run: () => void this.tabs.openRequest(request.collectionIdentifier, request.relativePath, { preview: false }),
          runAlternative: async () => {
            const tab = await this.tabs.openRequest(request.collectionIdentifier, request.relativePath, { preview: false });
            await this.sending.sendOrCancel(tab);
          },
        };
      }),
      collections: this.collections.collections().map((summary) => ({
        identifier: `collection:${summary.identifier}`,
        title: summary.name,
        detail: summary.missing ? 'The folder is missing' : `${summary.requestCount} requests · ${summary.path}`,
        group: 'Collections',
        icon: 'stack' as const,
        unavailable: summary.missing ? 'The folder is missing' : undefined,
        run: () => {
          void this.collections.setCollectionExpanded(summary.identifier, true);
          this.tabs.openSettingsTab('collection', summary.identifier);
        },
      })),
      environments: [
        ...environments.map((environment) => ({
          identifier: `environment:${environmentKey(environment)}`,
          title: `Use the environment ${environment.name}`,
          detail: environment.active ? 'In use' : whereIfNeeded(environment, environments),
          group: 'Environments',
          icon: 'globe' as const,
          unavailable: environment.problem ? 'Its file could not be read' : undefined,
          run: () => void this.environments.use(environment),
        })),
        ...(this.environments.active()
          ? [{ identifier: 'environment:none', title: 'Use no environment', detail: '', group: 'Environments', icon: 'globe' as const, run: () => void this.environments.use(undefined) }]
          : []),
        {
          identifier: 'environment:manage',
          title: 'Manage the environments',
          detail: 'Cmd+E',
          group: 'Environments',
          icon: 'settings' as const,
          run: () => this.environments.openDialog(),
        },
      ],
      commands: this.commands.withAvailability().map(({ command, available, reason }) => ({
        identifier: `command:${command.identifier}`,
        title: command.title,
        detail: command.group,
        group: command.group,
        icon: command.icon,
        shortcut: command.shortcut,
        unavailable: available ? undefined : (reason ?? 'Not available now'),
        run: command.run,
      })),
    };
  }
}

function readRecent(): string[] {
  try {
    const stored = JSON.parse(localStorage.getItem(RECENT_KEY) ?? '[]');
    return Array.isArray(stored) ? stored.filter((entry) => typeof entry === 'string') : [];
  } catch {
    return [];
  }
}
