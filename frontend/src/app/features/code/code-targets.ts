import type { ResolvedRequest } from '@backend/domain';

/** A language and client of the code dialog. */
export interface CodeTarget {
  key: string;
  label: string;
  target: string;
  client: string;
  language: 'javascript' | 'text';
}

/** cURL first, then the others httpsnippet offers. */
export const CODE_TARGETS: CodeTarget[] = [
  { key: 'curl', label: 'cURL', target: 'shell', client: 'curl', language: 'text' },
  { key: 'httpie', label: 'HTTPie', target: 'shell', client: 'httpie', language: 'text' },
  { key: 'wget', label: 'Wget', target: 'shell', client: 'wget', language: 'text' },
  { key: 'js-fetch', label: 'JavaScript · fetch', target: 'javascript', client: 'fetch', language: 'javascript' },
  { key: 'js-axios', label: 'JavaScript · axios', target: 'javascript', client: 'axios', language: 'javascript' },
  { key: 'js-xhr', label: 'JavaScript · XHR', target: 'javascript', client: 'xhr', language: 'javascript' },
  { key: 'node-native', label: 'Node · http', target: 'node', client: 'native', language: 'javascript' },
  { key: 'node-axios', label: 'Node · axios', target: 'node', client: 'axios', language: 'javascript' },
  { key: 'node-fetch', label: 'Node · fetch', target: 'node', client: 'fetch', language: 'javascript' },
  { key: 'python-requests', label: 'Python · requests', target: 'python', client: 'requests', language: 'text' },
  { key: 'python-http', label: 'Python · http.client', target: 'python', client: 'python3', language: 'text' },
  { key: 'go', label: 'Go', target: 'go', client: 'native', language: 'text' },
  { key: 'java-okhttp', label: 'Java · OkHttp', target: 'java', client: 'okhttp', language: 'text' },
  { key: 'java-httpclient', label: 'Java · HttpClient', target: 'java', client: 'nethttp', language: 'text' },
  { key: 'kotlin', label: 'Kotlin · OkHttp', target: 'kotlin', client: 'okhttp', language: 'text' },
  { key: 'csharp-httpclient', label: 'C# · HttpClient', target: 'csharp', client: 'httpclient', language: 'text' },
  { key: 'csharp-restsharp', label: 'C# · RestSharp', target: 'csharp', client: 'restsharp', language: 'text' },
  { key: 'php-curl', label: 'PHP · cURL', target: 'php', client: 'curl', language: 'text' },
  { key: 'php-guzzle', label: 'PHP · Guzzle', target: 'php', client: 'guzzle', language: 'text' },
  { key: 'ruby', label: 'Ruby', target: 'ruby', client: 'native', language: 'text' },
  { key: 'swift', label: 'Swift', target: 'swift', client: 'nsurlsession', language: 'text' },
  { key: 'objc', label: 'Objective-C', target: 'objc', client: 'nsurlsession', language: 'text' },
  { key: 'c', label: 'C · libcurl', target: 'c', client: 'libcurl', language: 'text' },
  { key: 'powershell', label: 'PowerShell', target: 'powershell', client: 'webrequest', language: 'text' },
  { key: 'r', label: 'R · httr', target: 'r', client: 'httr', language: 'text' },
  { key: 'http', label: 'Raw HTTP', target: 'http', client: 'http1.1', language: 'text' },
];

/** Quotes a shell word with single quotes. */
export function shellQuote(text: string): string {
  return `'${text.replace(/'/g, `'\\''`)}'`;
}

/** The request as a cURL command, one option per line. */
export function curlCommand(request: ResolvedRequest, long = false): string {
  const parts: string[] = [];
  const flag = (short: string, longName: string) => (long ? longName : short);
  parts.push(`curl ${request.method === 'GET' ? '' : `${flag('-X', '--request')} ${request.method} `}${shellQuote(request.url)}`.replace(/\s+'/, " '"));
  const skipped = new Set(['host', 'content-length', 'accept-encoding']);
  for (const header of request.headers ?? []) {
    if (skipped.has(header.name.toLowerCase())) continue;
    if (request.bodyType === 'multipart-form' && header.name.toLowerCase() === 'content-type') continue;
    parts.push(`${flag('-H', '--header')} ${shellQuote(`${header.name}: ${header.value}`)}`);
  }
  switch (request.bodyType) {
    case 'multipart-form':
      for (const field of request.form ?? []) {
        parts.push(`${flag('-F', '--form')} ${shellQuote(field.file ? `${field.name}=@${field.file}${field.contentType ? `;type=${field.contentType}` : ''}` : `${field.name}=${field.value}`)}`);
      }
      break;
    case 'form-urlencoded':
      for (const field of request.form ?? []) {
        parts.push(`--data-urlencode ${shellQuote(`${field.name}=${field.value}`)}`);
      }
      break;
    case 'file':
      if (request.bodyFile) parts.push(`--data-binary ${shellQuote('@' + request.bodyFile)}`);
      break;
    default:
      if (request.body) parts.push(`--data-raw ${shellQuote(request.body)}`);
  }
  if (request.headers?.some((header) => header.name.toLowerCase() === 'accept-encoding')) parts.push('--compressed');
  return parts.join(' \\\n  ');
}

/** The request as a HAR request, for httpsnippet. */
export function harRequest(request: ResolvedRequest): Record<string, unknown> {
  let url: URL | undefined;
  try {
    url = new URL(request.url);
  } catch {
    url = undefined;
  }
  const queryString = url ? [...url.searchParams.entries()].map(([name, value]) => ({ name, value })) : [];
  const har: Record<string, unknown> = {
    method: request.method,
    url: url ? `${url.origin}${url.pathname}` : request.url,
    httpVersion: 'HTTP/1.1',
    headers: (request.headers ?? []).filter((header) => !['host', 'content-length'].includes(header.name.toLowerCase())).map((header) => ({ name: header.name, value: header.value })),
    queryString,
    cookies: [],
    headersSize: -1,
    bodySize: -1,
  };
  if (request.bodyType === 'multipart-form') {
    har['postData'] = {
      mimeType: 'multipart/form-data',
      params: (request.form ?? []).map((field) => (field.file ? { name: field.name, fileName: field.file, contentType: field.contentType || undefined } : { name: field.name, value: field.value })),
    };
    har['headers'] = (har['headers'] as { name: string }[]).filter((header) => header.name.toLowerCase() !== 'content-type');
  } else if (request.bodyType === 'form-urlencoded') {
    har['postData'] = { mimeType: 'application/x-www-form-urlencoded', params: (request.form ?? []).map((field) => ({ name: field.name, value: field.value })) };
  } else if (request.body) {
    har['postData'] = { mimeType: request.mimeType || 'text/plain', text: request.body };
  }
  return har;
}

/** Generates code for a target. */
export async function generateCode(request: ResolvedRequest, target: CodeTarget, long: boolean): Promise<string> {
  if (target.key === 'curl') return curlCommand(request, long);
  const { HTTPSnippet } = await import('httpsnippet-lite');
  const snippet = new HTTPSnippet(harRequest(request) as never);
  const output = await snippet.convert(target.target as never, target.client, {});
  return Array.isArray(output) ? output.join('\n') : (output ?? '');
}
