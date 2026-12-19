import { Injectable, computed, inject, signal } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { Service as UpdatesService, type Release, type Status } from '@backend/features/updates';
import { ToastStore } from '@core/notifications/toast-store';
import { readFailure } from '@core/runtime/failure';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { formatVersion } from '@shared/version-label';

/** Where the update flow stands, as the dialog and the status bar show it. */
export type UpdatePhase =
  | 'idle'
  | 'checking'
  | 'up-to-date'
  | 'available'
  | 'downloading'
  | 'installing'
  | 'ready'
  | 'restarting'
  | 'check-failed'
  | 'install-failed';

/** Bytes downloaded so far, and the total when the server announced it. */
export interface DownloadProgress {
  written: number;
  total: number;
}

/** Events the Wails updater emits while it installs an update. */
const UPDATER_EVENTS = {
  downloadStarted: 'wails:updater:download-started',
  downloadProgress: 'wails:updater:download-progress',
  verifying: 'wails:updater:verifying',
  installing: 'wails:updater:installing',
  ready: 'wails:updater:update-ready',
  error: 'wails:updater:error',
} as const;

/** Delay before the first silent check, so it never slows the start. */
const STARTUP_CHECK_DELAY_MILLISECONDS = 10_000;
/** Time between two silent checks while the application stays open. */
const CHECK_INTERVAL_MILLISECONDS = 6 * 60 * 60 * 1000;

/** Told when this build has no release repository to update from. */
export const NOT_SET_UP_MESSAGE = 'Updates are not set up for this build.';

const INSTALLING_PHASES: ReadonlySet<UpdatePhase> = new Set([
  'downloading',
  'installing',
  'ready',
  'restarting',
]);

/**
 * Drives application updates: a periodic check that finds a release and its
 * changes, an installation the user confirms, and the restart into the new
 * version. A build without a release repository never checks.
 */
@Injectable({ providedIn: 'root' })
export class UpdateStore {
  private readonly toasts = inject(ToastStore);

  readonly currentVersion = signal('');
  /** Whether this build can update itself; nothing is checked otherwise. */
  readonly configured = signal(false);
  readonly phase = signal<UpdatePhase>('idle');
  readonly release = signal<Release | null>(null);
  /** Why the update must be installed by hand; empty when it installs here. */
  readonly installBlocker = signal('');
  readonly progress = signal<DownloadProgress | null>(null);
  readonly error = signal<string | null>(null);
  readonly dialogOpen = signal(false);
  /** Whether the application looks for updates on its own. */
  readonly automaticChecks = signal(true);
  /** Days a release must have been published before it is offered. */
  readonly minimumReleaseAge = signal(0);

  /** A short label for the status bar while an update waits for the user. */
  readonly hint = computed(() => {
    switch (this.phase()) {
      case 'available':
        return 'Update available';
      case 'downloading':
      case 'installing':
        return 'Updating…';
      case 'ready':
        return 'Restart to update';
      case 'install-failed':
        return 'Update failed';
      default:
        return null;
    }
  });

  private started = false;
  private announcedVersion = '';

  /** Reads the state and the preferences, then checks now and then. */
  async start(): Promise<void> {
    if (this.started) {
      return;
    }
    this.started = true;
    try {
      const status = await UpdatesService.Status();
      this.currentVersion.set(status.currentVersion);
      this.configured.set(status.configured);
      this.automaticChecks.set(await UpdatesService.AutomaticChecks());
      this.minimumReleaseAge.set(await UpdatesService.MinimumReleaseAge());
    } catch {
      // Unknown: the settings page shows what it can, nothing is checked.
      return;
    }
    if (!this.configured()) {
      return;
    }
    this.listenToUpdater();
    setTimeout(() => void this.checkQuietly(), STARTUP_CHECK_DELAY_MILLISECONDS);
    setInterval(() => void this.checkQuietly(), CHECK_INTERVAL_MILLISECONDS);
  }

  async setAutomaticChecks(enabled: boolean): Promise<void> {
    this.automaticChecks.set(enabled);
    try {
      await UpdatesService.SetAutomaticChecks(enabled);
    } catch (error) {
      this.automaticChecks.set(!enabled);
      this.toasts.showFailure(error);
    }
  }

  async setMinimumReleaseAge(days: number): Promise<void> {
    const previous = this.minimumReleaseAge();
    this.minimumReleaseAge.set(days);
    try {
      await UpdatesService.SetMinimumReleaseAge(days);
    } catch (error) {
      this.minimumReleaseAge.set(previous);
      this.toasts.showFailure(error);
    }
  }

  /** Opens the dialog and looks for an update, unless one is under way. */
  async check(): Promise<void> {
    if (!this.configured()) {
      this.toasts.show(NOT_SET_UP_MESSAGE);
      return;
    }
    this.dialogOpen.set(true);
    if (INSTALLING_PHASES.has(this.phase())) {
      return;
    }
    this.phase.set('checking');
    this.error.set(null);
    try {
      this.apply(await UpdatesService.Check());
    } catch (error) {
      this.error.set(readFailure(error).message);
      this.phase.set('check-failed');
    }
  }

  /** Downloads and stages the update the user confirmed. */
  async install(): Promise<void> {
    const release = this.release();
    if (!release || this.installBlocker()) {
      return;
    }
    this.error.set(null);
    this.progress.set({ written: 0, total: release.size });
    this.phase.set('downloading');
    try {
      await UpdatesService.Install();
    } catch (error) {
      this.fail(error);
    }
  }

  /** Quits and starts the installed version. */
  async restart(): Promise<void> {
    this.phase.set('restarting');
    try {
      await UpdatesService.Restart();
    } catch (error) {
      this.fail(error);
    }
  }

  /** Opens the release page, where the update can be downloaded by hand. */
  openReleasePage(): void {
    const url = this.release()?.url;
    if (url) {
      void ApplicationService.OpenURL(url).catch((error: unknown) => this.toasts.showFailure(error));
    }
  }

  openDialog(): void {
    this.dialogOpen.set(true);
  }

  /** Hides the dialog; a download in progress carries on. */
  closeDialog(): void {
    this.dialogOpen.set(false);
    const phase = this.phase();
    if (phase === 'checking' || phase === 'up-to-date' || phase === 'check-failed') {
      this.phase.set('idle');
    }
  }

  private async checkQuietly(): Promise<void> {
    if (!this.configured() || !this.automaticChecks() || this.phase() !== 'idle') {
      return;
    }
    try {
      if (!isReleaseVersion(this.currentVersion())) {
        return;
      }
      const status = await UpdatesService.Check();
      // A check the user started meanwhile has the last word.
      if (this.phase() === 'idle' && status.release) {
        this.apply(status);
        this.announce(status.release);
      }
    } catch {
      // A silent check stays silent: the user can still check by hand.
    }
  }

  /** Tells once per version that an update waits, without opening the dialog. */
  private announce(release: Release): void {
    if (release.version === this.announcedVersion) {
      return;
    }
    this.announcedVersion = release.version;
    this.toasts.show(`Rivet ${formatVersion(release.version)} is available`, 'information', {
      label: "See what's new",
      run: () => this.openDialog(),
    });
  }

  private apply(status: Status): void {
    this.currentVersion.set(status.currentVersion);
    this.release.set(status.release);
    this.installBlocker.set(status.installBlocker);
    this.phase.set(phaseOf(status));
  }

  private fail(error: unknown): void {
    this.error.set(readFailure(error).message);
    this.phase.set('install-failed');
    this.dialogOpen.set(true);
  }

  private listenToUpdater(): void {
    onRuntimeEvent(UPDATER_EVENTS.downloadStarted, () => this.phase.set('downloading'));
    onRuntimeEvent<unknown>(UPDATER_EVENTS.downloadProgress, (data) => {
      const progress = payloadOf<Partial<DownloadProgress>>(data);
      this.progress.set({ written: progress?.written ?? 0, total: progress?.total ?? 0 });
    });
    onRuntimeEvent(UPDATER_EVENTS.verifying, () => this.phase.set('installing'));
    onRuntimeEvent(UPDATER_EVENTS.installing, () => this.phase.set('installing'));
    onRuntimeEvent(UPDATER_EVENTS.ready, () => this.phase.set('ready'));
    onRuntimeEvent<unknown>(UPDATER_EVENTS.error, (data) => {
      // Check failures come back from Check itself; only an installation
      // running in the background needs the event.
      if (this.phase() === 'downloading' || this.phase() === 'installing') {
        const information = payloadOf<{ message?: string }>(data);
        this.fail(information?.message ?? 'The update could not be installed.');
      }
    });
  }
}

/** Maps the updater state reported by Go to the phase the dialog renders. */
export function phaseOf(status: Status): UpdatePhase {
  switch (status.state) {
    case 'downloading':
      return 'downloading';
    case 'verifying':
    case 'installing':
      return 'installing';
    case 'ready':
      return 'ready';
    default:
      return status.release ? 'available' : 'up-to-date';
  }
}

/** Reports whether a version is a published release rather than "dev". */
export function isReleaseVersion(version: string): boolean {
  return /^v?\d+(\.\d+)*(-[0-9A-Za-z.-]+)?$/.test(version.trim());
}

/** Wails wraps the payload in an array when an event carries several. */
function payloadOf<T>(data: unknown): T | undefined {
  return (Array.isArray(data) ? data[0] : data) as T | undefined;
}
