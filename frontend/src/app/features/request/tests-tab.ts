import { Component, computed, input, output } from '@angular/core';
import type { Assertion, Request } from '@backend/domain';
import { AssertionTable } from '@shared/assertion-table';
import { CodeEditor } from '@shared/editor/code-editor';

/** The assertion table, then the test script. */
@Component({
  selector: 'app-tests-tab',
  imports: [AssertionTable, CodeEditor],
  template: `
    <h3>Assertions</h3>
    <app-assertion-table [rows]="assertions()" [suggestions]="suggestions()" (rowsChange)="assertionsChange.emit($event)" />
    <h3>Test script</h3>
    <app-code-editor class="editor" language="javascript" label="Test script" [value]="tests()" placeholder='test("status is 200", function () { expect(res.getStatus()).to.equal(200); });' (valueChange)="testsChange.emit($event)" />
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      min-height: 0;
    }
    h3 {
      margin: var(--space-2) 0 var(--space-3);
      color: var(--color-text-muted);
      font-size: var(--text-xs);
      font-weight: 600;
      letter-spacing: 0.06em;
      text-transform: uppercase;
    }
    h3:not(:first-child) {
      margin-top: var(--space-7);
    }
    .editor {
      flex: 1;
      min-height: 160px;
      margin: 0 calc(var(--space-6) * -1);
    }
  `,
})
export class TestsTab {
  readonly assertions = input.required<Assertion[]>();
  readonly tests = input.required<string>();
  readonly suggestions = input<string[]>([]);
  readonly assertionsChange = output<Assertion[]>();
  readonly testsChange = output<string>();
}

/** The Tests tab of a request. */
@Component({
  selector: 'app-request-tests-tab',
  imports: [TestsTab],
  template: `
    <app-tests-tab
      [assertions]="request().assertions ?? []"
      [tests]="request().scripts.tests"
      [suggestions]="suggestions()"
      (assertionsChange)="requestChange.emit({ ...request(), assertions: $event })"
      (testsChange)="requestChange.emit({ ...request(), scripts: { ...request().scripts, tests: $event } })"
    />
  `,
  styles: `
    :host {
      display: block;
      height: 100%;
    }
  `,
})
export class RequestTestsTab {
  readonly request = input.required<Request>();
  /** The last response's body, for res.body paths. */
  readonly lastBody = input<unknown>(undefined);
  readonly requestChange = output<Request>();

  protected readonly suggestions = computed(() => {
    const paths = ['res.status', 'res.statusText', 'res.responseTime', 'res.headers.content-type'];
    const walk = (value: unknown, prefix: string, depth: number) => {
      if (depth > 3 || paths.length > 60) return;
      if (Array.isArray(value)) {
        if (value.length) walk(value[0], `${prefix}[0]`, depth + 1);
      } else if (value && typeof value === 'object') {
        for (const [key, child] of Object.entries(value)) {
          const path = /^[A-Za-z_$][\w$]*$/.test(key) ? `${prefix}.${key}` : `${prefix}['${key}']`;
          paths.push(path);
          walk(child, path, depth + 1);
        }
      }
    };
    walk(this.lastBody(), 'res.body', 0);
    return paths;
  });
}
