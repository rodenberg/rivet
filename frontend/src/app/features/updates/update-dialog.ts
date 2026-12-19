import { Component, computed, inject } from '@angular/core';
import { UpdateStore } from '@core/updates/update-store';
import { DialogFrame } from '@shared/dialog-frame';
import { formatSize } from '@shared/format';
import { Icon } from '@shared/icon';
import { formatVersion } from '@shared/version-label';
import { ReleaseChanges } from './release-changes';

const PERCENT = 100;

/**
 * Asks before installing an update, shows what changed since the running
 * version, follows the download and offers the restart.
 */
@Component({
  selector: 'app-update-dialog',
  imports: [DialogFrame, Icon, ReleaseChanges],
  templateUrl: './update-dialog.html',
  styleUrl: './update-dialog.css',
})
export class UpdateDialog {
  protected readonly updates = inject(UpdateStore);

  protected readonly currentLabel = computed(() => formatVersion(this.updates.currentVersion()));
  protected readonly releaseLabel = computed(() => formatVersion(this.updates.release()?.version));
  protected readonly title = computed(() => {
    const version = this.releaseLabel();
    switch (this.updates.phase()) {
      case 'checking':
        return 'Checking for updates…';
      case 'up-to-date':
        return 'Rivet is up to date';
      case 'check-failed':
        return 'Could not check for updates';
      case 'downloading':
        return `Downloading Rivet ${version}…`;
      case 'installing':
        return `Installing Rivet ${version}…`;
      case 'ready':
        return `Rivet ${version} is ready`;
      case 'restarting':
        return 'Restarting…';
      case 'install-failed':
        return 'The update could not be installed';
      default:
        return `Rivet ${version} is available`;
    }
  });
  protected readonly details = computed(() => {
    const release = this.updates.release();
    const parts = [`You are running ${this.currentLabel()}`];
    if (release?.publishedAt) {
      parts.push(`Released ${new Date(release.publishedAt).toLocaleDateString(undefined, { dateStyle: 'medium' })}`);
    }
    if (release && release.size > 0 && !this.updates.installBlocker()) {
      parts.push(`${formatSize(release.size)} to download`);
    }
    return parts.join(' · ');
  });
  protected readonly percent = computed(() => {
    const progress = this.updates.progress();
    if (!progress || progress.total <= 0) {
      return null;
    }
    return Math.min(PERCENT, Math.round((progress.written / progress.total) * PERCENT));
  });
  protected readonly changes = computed(() => this.updates.release()?.changes ?? []);
  protected readonly showsChanges = computed(() => {
    const phase = this.updates.phase();
    return this.changes().length > 0 && (phase === 'available' || phase === 'downloading' || phase === 'installing' || phase === 'ready');
  });
}
