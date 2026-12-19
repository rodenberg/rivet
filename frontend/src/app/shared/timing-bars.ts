import { Component, computed, input } from '@angular/core';
import type { Timing } from '@backend/domain';
import { formatDuration } from '@core/requests/request-model';

interface Phase {
  label: string;
  start: number;
  duration: number;
  reused: boolean;
}

/** The phases of an exchange as bars along the total time. */
@Component({
  selector: 'app-timing-bars',
  template: `
    @for (phase of phases(); track phase.label) {
      <span class="label">{{ phase.label }}</span>
      <span class="track">
        @if (!phase.reused) {
          <span class="bar" [style.left.%]="(phase.start / total()) * 100" [style.width.%]="Math.max(0.6, (phase.duration / total()) * 100)"></span>
        }
      </span>
      <span class="value">{{ phase.reused ? 'reused' : format(phase.duration) }}</span>
    }
  `,
  styles: `
    :host {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr) 64px;
      gap: var(--space-4) var(--space-6);
      align-items: center;
      font-size: var(--text-sm);
    }
    .label {
      color: var(--color-text-muted);
    }
    .track {
      position: relative;
      height: 8px;
      border-radius: 4px;
      background: var(--color-active);
    }
    .bar {
      position: absolute;
      top: 0;
      bottom: 0;
      border-radius: 4px;
      background: var(--color-accent);
    }
    .value {
      color: var(--color-text-strong);
      text-align: right;
      font-variant-numeric: tabular-nums;
    }
  `,
})
export class TimingBars {
  readonly timing = input.required<Timing>();
  protected readonly Math = Math;
  protected readonly format = formatDuration;

  protected readonly phases = computed<Phase[]>(() => {
    const timing = this.timing();
    const reused = timing.connectionReused;
    const entries: [string, number, boolean][] = [
      ['DNS lookup', timing.dnsLookup, reused],
      ['TCP connection', timing.connection, reused],
      ['TLS handshake', timing.tlsHandshake, reused],
      ['Request sent', timing.requestSent, false],
      ['Waiting for the server', timing.waiting, false],
      ['Download', timing.download, false],
    ];
    let start = 0;
    return entries.map(([label, duration, phaseReused]) => {
      const phase = { label, start, duration, reused: phaseReused };
      start += duration;
      return phase;
    });
  });

  protected readonly total = computed(() => Math.max(1, this.phases().reduce((sum, phase) => sum + phase.duration, 0)));
}
