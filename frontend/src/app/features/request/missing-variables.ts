import { Component, computed, inject, input } from '@angular/core';
import type { Request } from '@backend/domain';
import { VariablesStore } from '@core/environments/variables-store';
import { EnvironmentsStore } from '@core/environments/environments-store';
import { Icon } from '@shared/icon';

/** The variables a request uses that have no value in any scope. */
export function missingVariables(request: Request, resolves: (name: string) => boolean): string[] {
  const texts = [
    request.url,
    request.body.text,
    request.body.query,
    request.body.variables,
    ...(request.headers ?? []).flatMap((row) => (row.disabled ? [] : [row.name, row.value])),
    ...(request.parameters ?? []).flatMap((row) => (row.disabled ? [] : [row.value])),
    ...(request.body.form ?? []).flatMap((row) => (row.disabled ? [] : [row.value])),
  ];
  const missing = new Set<string>();
  for (const text of texts) {
    for (const match of (text ?? '').matchAll(/\{\{\s*([^{}]+?)\s*\}\}/g)) {
      if (!resolves(match[1])) missing.add(match[1]);
    }
  }
  return [...missing];
}

/** A note naming the variables without a value, with a way to add them. */
@Component({
  selector: 'app-missing-variables',
  imports: [Icon],
  template: `
    @if (missing().length) {
      <div class="note">
        <app-icon name="warningCircle" [size]="16" />
        <span>
          @if (missing().length === 1) {
            <code>{{ '{{' + missing()[0] + '}}' }}</code> has no value in any scope. It is sent as written.
          } @else {
            {{ missing().length }} variables have no value: @for (name of missing(); track name; let last = $last) {<code>{{ name }}</code>{{ last ? '.' : ', ' }}}
          }
        </span>
        <button class="link-button" type="button" (click)="environments.openDialog()">Add {{ missing().length === 1 ? 'it' : 'them' }} to {{ environments.active()?.name ?? 'an environment' }}</button>
      </div>
    }
  `,
  styles: `
    .note {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      margin-bottom: var(--space-5);
      padding: var(--space-4) var(--space-5);
      border-radius: var(--radius-md);
      background: color-mix(in srgb, var(--color-warning) 12%, transparent);
      color: var(--color-text);
      font-size: var(--text-sm);
    }
    .note app-icon {
      color: var(--color-warning);
    }
    .note span {
      flex: 1;
    }
    code {
      font-family: var(--font-mono);
      color: var(--variable-missing-text);
    }
    .link-button {
      color: var(--color-accent);
      white-space: nowrap;
    }
  `,
})
export class MissingVariables {
  readonly request = input.required<Request>();
  private readonly variables = inject(VariablesStore);
  protected readonly environments = inject(EnvironmentsStore);
  protected readonly missing = computed(() => missingVariables(this.request(), (name) => this.variables.resolves(name)));
}
