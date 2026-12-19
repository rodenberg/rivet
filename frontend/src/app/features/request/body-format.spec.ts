import { describe, expect, it } from 'vitest';
import { formatJSON, formatXML } from './body-format';

describe('formatJSON', () => {
  it('pretty prints with two spaces', () => {
    expect(formatJSON('{"a":1,"b":[true,null]}')).toBe('{\n  "a": 1,\n  "b": [\n    true,\n    null\n  ]\n}');
  });

  it('keeps variables outside strings and inside them', () => {
    expect(formatJSON('{"id":{{orderId}},"name":"{{name}}"}')).toBe('{\n  "id": {{orderId}},\n  "name": "{{name}}"\n}');
  });

  it('gives up on text that is not JSON', () => {
    expect(formatJSON('{"a":')).toBeUndefined();
  });
});

describe('formatXML', () => {
  it('puts one element per line and keeps short text on its line', () => {
    expect(formatXML('<order><id>1</id><lines><line sku="a"/></lines></order>')).toBe(
      '<order>\n  <id>1</id>\n  <lines>\n    <line sku="a"/>\n  </lines>\n</order>',
    );
  });

  it('gives up on text that is not XML', () => {
    expect(formatXML('<a><b></a>')).toBeUndefined();
  });
});

describe('formatJSON with escapes', () => {
  it('does not take an escaped quote for the end of a string', () => {
    expect(formatJSON('{"a":"say \\"{{x}}\\"","b":{{y}}}')).toBe('{\n  "a": "say \\"{{x}}\\"",\n  "b": {{y}}\n}');
  });
});
