import { Component, computed, input } from '@angular/core';
import { Marked } from 'marked';
import { escapeHtml } from './markdown';

/** Markdown for docs, with any HTML in the source shown as text. */
const markdown = new Marked({
  gfm: true,
  breaks: false,
  renderer: {
    html({ text }) {
      return escapeHtml(text);
    },
  },
});

/** Renders the Markdown docs of a request, folder or collection. */
export function renderDocs(source: string): string {
  return markdown.parse(source, { async: false }) as string;
}

@Component({
  selector: 'app-docs-view',
  template: '<div class="docs" [innerHTML]="html()"></div>',
  styles: `
    .docs {
      color: var(--color-text);
      font-size: var(--text-md);
      line-height: 1.6;
      user-select: text;
    }
    .docs :is(h1, h2, h3) {
      color: var(--color-text-strong);
      line-height: 1.3;
    }
    .docs code {
      padding: 1px 4px;
      border-radius: var(--radius-sm);
      background: var(--color-active);
      font-family: var(--font-mono);
      font-size: 0.9em;
    }
    .docs pre {
      padding: var(--space-5);
      border-radius: var(--radius-md);
      background: var(--color-field);
      overflow: auto;
    }
    .docs pre code {
      padding: 0;
      background: none;
    }
    .docs a {
      color: var(--color-accent);
    }
    .docs table {
      border-collapse: collapse;
    }
    .docs th,
    .docs td {
      padding: var(--space-3) var(--space-5);
      border: 1px solid var(--color-border);
    }
  `,
})
export class DocsView {
  readonly source = input('');
  protected readonly html = computed(() => renderDocs(this.source()));
}
