import { describe, expect, it } from 'vitest';
import { renderMarkdown } from './markdown';

describe('renderMarkdown', () => {
  it('renders headings, bullets and paragraphs', () => {
    expect(renderMarkdown('## Summary\nA day.\nStill the day.\n\n- one\n- two')).toBe(
      '<h2>Summary</h2>\n<p>A day. Still the day.</p>\n<ul>\n<li>one</li>\n<li>two</li>\n</ul>',
    );
    expect(renderMarkdown('#### Deep')).toBe('<h3>Deep</h3>');
  });

  it('renders task checkboxes', () => {
    expect(renderMarkdown('- [ ] Send the list\n- [x] Done')).toContain(
      '<li class="task"><input type="checkbox" disabled>Send the list</li>',
    );
    expect(renderMarkdown('- [x] Done')).toContain('disabled checked');
  });

  it('escapes HTML in the source', () => {
    const html = renderMarkdown('<script>alert(1)</script> and <b>bold</b>');
    expect(html).not.toContain('<script>');
    expect(html).toContain('&lt;script&gt;');
  });

  it('renders bold, italics and code inline', () => {
    expect(renderMarkdown('**Coupa** with `es.contracts` and *care*')).toBe(
      '<p><strong>Coupa</strong> with <code>es.contracts</code> and <em>care</em></p>',
    );
  });
});
