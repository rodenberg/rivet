import { Injectable, computed, effect, inject, signal } from '@angular/core';
import { Service as Environments, type Listed } from '@backend/features/environments';
import type { CollectionsChangedEvent, EnvironmentReference } from '@backend/domain';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { CollectionsStore } from '@core/collections/collections-store';
import { ToastStore } from '@core/notifications/toast-store';

/** Where environments made in the app are kept: in no collection. */
export const IN_APP = '';

/** The swatches an environment can take, by name. */
export const ENVIRONMENT_COLORS: { name: string; value: string }[] = [
  { name: 'green', value: '#30a46c' },
  { name: 'amber', value: '#e5a23a' },
  { name: 'red', value: '#e5484d' },
  { name: 'teal', value: '#12a5b0' },
  { name: 'violet', value: '#a48bff' },
  { name: 'grey', value: '#8b8d98' },
];

/** The CSS color of an environment's color name or value. */
export function environmentColor(color: string | undefined): string {
  if (!color) return 'var(--color-text-subtle)';
  return ENVIRONMENT_COLORS.find((entry) => entry.name === color)?.value ?? color;
}

/** Identifies an environment in a list or a select. */
export function environmentKey(environment: EnvironmentReference): string {
  return `${environment.collectionIdentifier}/${environment.name}`;
}

/** The collection of an environment, told only when its name is not enough. */
export function whereIfNeeded(environment: Listed, list: Listed[]): string {
  const shared = list.filter((other) => other.name.toLowerCase() === environment.name.toLowerCase()).length > 1;
  return shared ? environment.collectionName || 'Rivet' : '';
}

/**
 * Every environment there is, in one list, and the one in use: every
 * request uses its variables, whatever collection it is in.
 */
@Injectable({ providedIn: 'root' })
export class EnvironmentsStore {
  private readonly collections = inject(CollectionsStore);
  private readonly toasts = inject(ToastStore);

  readonly list = signal<Listed[]>([]);
  readonly active = computed(() => this.list().find((environment) => environment.active));
  readonly dialogOpen = signal(false);
  /** Whether the dialog starts by asking for a new environment. */
  readonly createOnOpen = signal(false);
  private loads = 0;

  constructor() {
    effect(() => {
      // Opening or closing a collection adds or removes its environments.
      this.collections.collections();
      void this.load();
    });
    onRuntimeEvent('environments:changed', () => void this.load());
    onRuntimeEvent<CollectionsChangedEvent>('collections:changed', (event) => {
      if (event.external) void this.load();
    });
  }

  async load(): Promise<void> {
    const load = ++this.loads;
    try {
      const list = (await Environments.All()) ?? [];
      // An older answer arriving late must not undo a newer one.
      if (load === this.loads) this.list.set(list);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  /** Uses an environment for every request, or none. */
  async use(environment: EnvironmentReference | undefined): Promise<void> {
    try {
      await Environments.Use(environment?.collectionIdentifier ?? IN_APP, environment?.name ?? '');
      await this.load();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  openDialog(create = false): void {
    this.createOnOpen.set(create);
    this.dialogOpen.set(true);
  }
}
