import { Component, computed, input } from '@angular/core';
import type { SendResult, TestResult } from '@backend/domain';
import { Icon } from '@shared/icon';

/** A summary bar, the assertions, the tests and the variables a send set. */
@Component({
  selector: 'app-response-tests',
  imports: [Icon],
  template: `
    @if (tests().length) {
      <div class="summary" [class.failed]="failed() > 0">
        <app-icon [name]="failed() ? 'failed' : 'passed'" [size]="18" />
        <strong>{{ failed() ? failed() + ' failed' : 'All passed' }}</strong>
        <span class="muted">{{ passed() }} of {{ tests().length }} passed</span>
        <span class="bar"><span [style.width.%]="(passed() / tests().length) * 100"></span></span>
      </div>
    } @else {
      <p class="muted">No assertions or tests. Add them in the Tests tab of the request.</p>
    }
    @for (group of groups(); track group.title) {
      @if (group.items.length) {
        <h3>{{ group.title }}</h3>
        @for (test of group.items; track $index) {
          <div class="row" [class.failed]="!test.passed">
            <app-icon [name]="test.passed ? 'passed' : 'failed'" [size]="15" />
            <div class="text">
              <span class="name">{{ test.name }}</span>
              @if (!test.passed) {
                <span class="detail">{{ test.message }}{{ test.actual ? ' · got ' + test.actual : '' }}</span>
              }
            </div>
            @if (test.source && test.source !== 'request') {
              <span class="source">{{ test.source }}</span>
            }
          </div>
        }
      }
    }
    @if (result().variablesSet?.length) {
      <h3>Variables set by this send</h3>
      @for (variable of result().variablesSet ?? []; track $index) {
        <div class="row variable">
          <span class="name monospace">{{ variable.name }}</span>
          <span class="detail monospace">{{ variable.value }}</span>
          <span class="source">{{ variable.scope }}</span>
        </div>
      }
    }
  `,
  styles: `
    .summary {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      margin-bottom: var(--space-6);
      color: var(--color-success);
    }
    .summary.failed {
      color: var(--color-danger);
    }
    .summary strong {
      color: var(--color-text-strong);
    }
    .bar {
      flex: 1;
      height: 6px;
      border-radius: 3px;
      background: var(--color-danger);
      overflow: hidden;
    }
    .summary:not(.failed) .bar {
      background: var(--color-active);
    }
    .bar span {
      display: block;
      height: 100%;
      background: var(--color-success);
    }
    h3 {
      margin: var(--space-6) 0 var(--space-3);
      color: var(--color-text-muted);
      font-size: var(--text-xs);
      font-weight: 600;
      letter-spacing: 0.06em;
      text-transform: uppercase;
    }
    .row {
      display: flex;
      align-items: flex-start;
      gap: var(--space-4);
      padding: var(--space-3) 0;
      border-bottom: 1px solid var(--color-border);
      font-size: var(--text-sm);
    }
    .row app-icon {
      margin-top: 2px;
      color: var(--color-success);
    }
    .row.failed app-icon {
      color: var(--color-danger);
    }
    .text {
      display: flex;
      flex: 1;
      flex-direction: column;
      min-width: 0;
    }
    .name {
      color: var(--color-text-strong);
      font-family: var(--font-mono);
      word-break: break-word;
    }
    .detail {
      color: var(--color-danger);
      font-family: var(--font-mono);
      font-size: var(--text-xs);
      word-break: break-all;
    }
    .variable .detail {
      flex: 1;
      color: var(--color-text);
    }
    .source {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
  `,
})
export class ResponseTests {
  readonly result = input.required<SendResult>();
  protected readonly tests = computed<TestResult[]>(() => this.result().tests ?? []);
  protected readonly passed = computed(() => this.tests().filter((test) => test.passed).length);
  protected readonly failed = computed(() => this.tests().length - this.passed());
  protected readonly groups = computed(() => [
    { title: 'Assertions', items: this.tests().filter((test) => test.kind === 'assertion') },
    { title: 'Tests', items: this.tests().filter((test) => test.kind === 'test') },
  ]);
}
