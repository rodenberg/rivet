import { Component, computed, inject, input } from '@angular/core';
import type { Exchange, SendResult } from '@backend/domain';
import { ToastStore } from '@core/notifications/toast-store';
import { formatDuration } from '@core/requests/request-model';
import { TimingBars } from '@shared/timing-bars';
import { copyText } from '@shared/clipboard';
import { exchangeLabel, exchangeLines, timelineText } from './timeline-text';

/** The timing of the main exchange, then every exchange the send made. */
@Component({
  selector: 'app-response-timeline',
  imports: [TimingBars],
  template: `
    @if (main(); as main) {
      <h3>Timing</h3>
      <app-timing-bars [timing]="main.timing" />
    }
    <div class="exchange-head">
      <h3>Exchange</h3>
      <button class="link-button" type="button" (click)="copy()">Copy as text</button>
    </div>
    @for (exchange of exchanges(); track $index) {
      <section class="block">
        @if (exchanges().length > 1) {
          <div class="label">{{ label(exchange) }} · {{ duration(exchange.timing.total) }}</div>
        }
        @for (line of lines(exchange); track $index) {
          <div class="line" [attr.data-kind]="line.kind">{{ prefix[line.kind] }}{{ line.text }}</div>
        }
      </section>
    }
    @if (summary()) {
      <div class="line" data-kind="info">* {{ summary() }}</div>
    }
  `,
  styles: `
    :host {
      display: block;
      user-select: text;
    }
    h3 {
      margin: var(--space-2) 0 var(--space-5);
      color: var(--color-text-muted);
      font-size: var(--text-xs);
      font-weight: 600;
      letter-spacing: 0.08em;
      text-transform: uppercase;
    }
    .exchange-head {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
      margin-top: var(--space-7);
    }
    .block {
      margin-bottom: var(--space-5);
    }
    .label {
      margin-bottom: var(--space-2);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      font-weight: 600;
      text-transform: uppercase;
    }
    .line {
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      line-height: 1.7;
      white-space: pre-wrap;
      word-break: break-all;
    }
    .line[data-kind='info'] {
      color: var(--color-text-subtle);
    }
    .line[data-kind='sent'] {
      color: var(--color-info);
    }
    .line[data-kind='received'] {
      color: var(--method-get);
    }
  `,
})
export class ResponseTimeline {
  readonly result = input.required<SendResult>();
  private readonly toasts = inject(ToastStore);
  protected readonly prefix = { info: '* ', sent: '> ', received: '< ' };
  protected readonly label = exchangeLabel;
  protected readonly lines = exchangeLines;
  protected readonly duration = formatDuration;
  protected readonly exchanges = computed(() => this.result().exchanges ?? []);
  protected readonly main = computed(() => {
    const exchanges = this.exchanges().filter((exchange) => exchange.label === 'main' || exchange.label === 'redirect' || exchange.label === 'handshake');
    return exchanges[exchanges.length - 1] as Exchange | undefined;
  });
  protected readonly summary = computed(() => {
    const result = this.result();
    const tests = result.tests?.length ?? 0;
    const errors = result.scriptErrors?.length ?? 0;
    const parts: string[] = [];
    if (tests) parts.push(`${tests} tests and assertions ran`);
    if (errors) parts.push(`${errors} script errors`);
    if (result.response?.redirects) parts.push(`after ${result.response.redirects} redirects`);
    return parts.join(', ');
  });

  protected async copy(): Promise<void> {
    await copyText(timelineText(this.exchanges()));
    this.toasts.show('The Timeline is copied.', 'success');
  }
}
