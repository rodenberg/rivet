import { Component, input } from '@angular/core';
import { ApplicationService } from '@backend/app';
import type { ChangelogVersion } from '@backend/features/updates';
import { parseInlineMarkdown, type InlineSegment } from '@shared/inline-markdown';

/** What each version brings since the running one, newest first. */
@Component({
  selector: 'app-release-changes',
  template: `
    @for (version of versions(); track version.version) {
      <article>
        <h3>
          {{ version.version }}
          @if (version.date) {
            <span class="date">{{ version.date }}</span>
          }
        </h3>
        @for (section of version.sections ?? []; track $index) {
          @if (section.title) {
            <h4>{{ section.title }}</h4>
          }
          <ul>
            @for (item of section.items ?? []; track $index) {
              <li>
                @for (segment of segments(item); track $index) {
                  @switch (segment.kind) {
                    @case ('code') {
                      <code>{{ segment.text }}</code>
                    }
                    @case ('strong') {
                      <strong>{{ segment.text }}</strong>
                    }
                    @case ('emphasis') {
                      <em>{{ segment.text }}</em>
                    }
                    @case ('link') {
                      <a href="" (click)="open($event, segment)">{{ segment.text }}</a>
                    }
                    @default {
                      <span>{{ segment.text }}</span>
                    }
                  }
                }
              </li>
            }
          </ul>
        }
      </article>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-6);
      max-height: 320px;
      overflow-y: auto;
      padding: var(--space-5) var(--space-6);
      border-radius: var(--radius-md);
      background: var(--color-surface-raised);
      font-size: var(--text-sm);
    }
    h3 {
      margin: 0;
      color: var(--color-text-strong);
      font-size: var(--text-sm);
      font-weight: 650;
    }
    .date {
      margin-inline-start: var(--space-3);
      color: var(--color-text-subtle);
      font-weight: 400;
    }
    h4 {
      margin: var(--space-4) 0 var(--space-2);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      font-weight: 500;
    }
    ul {
      margin: 0;
      padding-inline-start: var(--space-7);
      color: var(--color-text);
      line-height: 1.55;
    }
    code {
      font-family: var(--font-mono);
      font-size: 0.92em;
    }
    a {
      color: var(--color-accent);
    }
  `,
})
export class ReleaseChanges {
  readonly versions = input.required<ChangelogVersion[]>();

  protected segments(text: string): InlineSegment[] {
    return parseInlineMarkdown(text);
  }

  protected open(event: Event, segment: InlineSegment): void {
    event.preventDefault();
    if (segment.kind === 'link') {
      void ApplicationService.OpenURL(segment.href);
    }
  }
}
