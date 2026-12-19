import { describe, expect, it } from 'vitest';
import { renderDocs } from './docs-markdown';

describe('renderDocs', () => {
  it('renders Markdown with tables', () => {
    const html = renderDocs('# Orders\n\n| a | b |\n|---|---|\n| 1 | 2 |');
    expect(html).toContain('<h1>Orders</h1>');
    expect(html).toContain('<table>');
  });

  it('shows HTML in the source as text', () => {
    const html = renderDocs('Hello <script>alert(1)</script> <img src=x onerror=alert(1)>');
    expect(html).not.toContain('<script>');
    expect(html).not.toContain('<img');
    expect(html).toContain('&lt;script&gt;');
  });
});
