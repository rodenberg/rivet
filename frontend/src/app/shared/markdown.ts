import { Component, computed, input } from '@angular/core';

/** Escapes text for HTML. */
export function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

/** Bold, italics and code inside a line, after escaping. */
function inline(text: string): string {
  return escapeHtml(text)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/(^|[\s(])\*([^*\s][^*]*)\*/g, '$1<em>$2</em>');
}

/**
 * Renders the small Markdown the digests and summaries use: headings,
 * paragraphs, bullet lists, task checkboxes, bold, italics and code. Any
 * HTML in the source is escaped, never rendered.
 */
export function renderMarkdown(source: string): string {
  const output: string[] = [];
  let paragraph: string[] = [];
  let inList = false;
  const flushParagraph = () => {
    if (paragraph.length) {
      output.push(`<p>${paragraph.map(inline).join(' ')}</p>`);
      paragraph = [];
    }
  };
  const closeList = () => {
    if (inList) {
      output.push('</ul>');
      inList = false;
    }
  };
  for (const rawLine of (source ?? '').replace(/\r\n/g, '\n').split('\n')) {
    const line = rawLine.trimEnd();
    const heading = /^(#{1,6})\s+(.*)$/.exec(line);
    const bullet = /^\s*[-*+]\s+(.*)$/.exec(line);
    if (heading) {
      flushParagraph();
      closeList();
      const level = Math.min(heading[1].length, 3);
      output.push(`<h${level}>${inline(heading[2])}</h${level}>`);
    } else if (bullet) {
      flushParagraph();
      if (!inList) {
        output.push('<ul>');
        inList = true;
      }
      const task = /^\[( |x|X)\]\s+(.*)$/.exec(bullet[1]);
      if (task) {
        const checked = task[1] !== ' ' ? ' checked' : '';
        output.push(
          `<li class="task"><input type="checkbox" disabled${checked}>${inline(task[2])}</li>`,
        );
      } else {
        output.push(`<li>${inline(bullet[1])}</li>`);
      }
    } else if (line.trim() === '') {
      flushParagraph();
      closeList();
    } else {
      closeList();
      paragraph.push(line.trim());
    }
  }
  flushParagraph();
  closeList();
  return output.join('\n');
}

/** Shows Markdown rendered by renderMarkdown. */
@Component({
  selector: 'app-markdown-view',
  template: '<div class="markdown" [innerHTML]="html()"></div>',
})
export class MarkdownView {
  readonly source = input('');
  protected readonly html = computed(() => renderMarkdown(this.source()));
}
