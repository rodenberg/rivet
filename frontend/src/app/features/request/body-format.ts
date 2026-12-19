/**
 * Pretty prints JSON that may hold {{variables}} outside strings: they are
 * swapped for placeholders while formatting, then put back.
 */
export function formatJSON(text: string): string | undefined {
  const variables: string[] = [];
  const replaced = replaceOutsideStrings(text, (variable) => {
    variables.push(variable);
    return `"__rivet_variable_${variables.length - 1}__"`;
  });
  try {
    const formatted = JSON.stringify(JSON.parse(replaced), null, 2);
    return formatted.replace(/"__rivet_variable_(\d+)__"/g, (_, index) => variables[Number(index)]);
  } catch {
    return undefined;
  }
}

/** Replaces the {{variables}} that are not inside a JSON string. */
function replaceOutsideStrings(text: string, replace: (variable: string) => string): string {
  let result = '';
  let inString = false;
  for (let index = 0; index < text.length; index++) {
    const character = text[index];
    if (inString) {
      result += character;
      if (character === '\\') {
        result += text[index + 1] ?? '';
        index++;
      } else if (character === '"') {
        inString = false;
      }
      continue;
    }
    if (character === '"') {
      inString = true;
      result += character;
      continue;
    }
    if (character === '{' && text[index + 1] === '{') {
      const end = text.indexOf('}}', index + 2);
      if (end > 0 && !text.slice(index + 2, end).includes('{')) {
        result += replace(text.slice(index, end + 2));
        index = end + 1;
        continue;
      }
    }
    result += character;
  }
  return result;
}

/** Re-indents XML, one element per line. */
export function formatXML(text: string): string | undefined {
  const parsed = new DOMParser().parseFromString(text, 'application/xml');
  if (parsed.getElementsByTagName('parsererror').length) return undefined;
  const lines: string[] = [];
  const tokens = text.replace(/>\s+</g, '><').split(/(?=<)|(?<=>)/).filter((token) => token.trim() !== '');
  let depth = 0;
  for (const token of tokens) {
    if (token.startsWith('</')) depth = Math.max(0, depth - 1);
    const last = lines[lines.length - 1];
    if (!token.startsWith('<') && last !== undefined) {
      lines[lines.length - 1] = last + token;
      continue;
    }
    if (token.startsWith('</') && last !== undefined && /^\s*<[^/!?][^>]*>[^<]*$/.test(last) && !last.trim().endsWith('/>')) {
      lines[lines.length - 1] = last + token;
      continue;
    }
    lines.push('  '.repeat(depth) + token);
    if (token.startsWith('<') && !token.startsWith('</') && !token.startsWith('<?') && !token.startsWith('<!') && !token.endsWith('/>')) depth++;
  }
  return lines.join('\n');
}
