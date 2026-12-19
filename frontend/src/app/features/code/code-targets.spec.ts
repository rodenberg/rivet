import { describe, expect, it } from 'vitest';
import { BodyType, type ResolvedRequest } from '@backend/domain';
import { CODE_TARGETS, curlCommand, generateCode, harRequest, shellQuote } from './code-targets';

function resolved(partial: Partial<ResolvedRequest> = {}): ResolvedRequest {
  return {
    name: 'Create order',
    method: 'POST',
    url: 'https://api.example.com/orders?expand=lines',
    headers: [
      { name: 'Content-Type', value: 'application/json' },
      { name: 'Host', value: 'api.example.com' },
      { name: 'Accept-Encoding', value: 'gzip' },
    ],
    bodyType: BodyType.BodyJSON,
    body: `{"note":"it's here"}`,
    form: [],
    bodyFile: '',
    mimeType: 'application/json',
    ...partial,
  } as ResolvedRequest;
}

describe('shellQuote', () => {
  it('quotes single quotes the POSIX way', () => {
    expect(shellQuote(`it's`)).toBe(`'it'\\''s'`);
  });
});

describe('curlCommand', () => {
  it('writes the method, headers, body and --compressed, without Host', () => {
    expect(curlCommand(resolved())).toBe(
      [`curl -X POST 'https://api.example.com/orders?expand=lines'`, `-H 'Content-Type: application/json'`, `--data-raw '{"note":"it'\\''s here"}'`, '--compressed'].join(' \\\n  '),
    );
  });

  it('leaves out -X for a GET and uses long options when asked', () => {
    const command = curlCommand(resolved({ method: 'GET', body: '', bodyType: BodyType.BodyNone, headers: [{ name: 'Accept', value: '*/*' }] }), true);
    expect(command).toBe(`curl 'https://api.example.com/orders?expand=lines' \\\n  --header 'Accept: */*'`);
  });

  it('writes multipart fields and files, letting curl set the boundary', () => {
    const command = curlCommand(
      resolved({
        bodyType: BodyType.BodyMultipartForm,
        headers: [{ name: 'Content-Type', value: 'multipart/form-data; boundary=x' }],
        form: [
          { name: 'title', value: 'Q3', file: '', contentType: '' },
          { name: 'file', value: '', file: '/tmp/report.pdf', contentType: 'application/pdf' },
        ],
      }),
    );
    expect(command).not.toContain('Content-Type');
    expect(command).toContain(`-F 'title=Q3'`);
    expect(command).toContain(`-F 'file=@/tmp/report.pdf;type=application/pdf'`);
  });

  it('writes form fields and binary files', () => {
    expect(curlCommand(resolved({ bodyType: BodyType.BodyFormURLEncoded, form: [{ name: 'a', value: 'b c', file: '', contentType: '' }] }))).toContain(`--data-urlencode 'a=b c'`);
    expect(curlCommand(resolved({ bodyType: BodyType.BodyBinaryFile, body: '', bodyFile: '/tmp/x.bin' }))).toContain(`--data-binary '@/tmp/x.bin'`);
  });
});

describe('harRequest', () => {
  it('splits the query string and drops Host', () => {
    const har = harRequest(resolved());
    expect(har['url']).toBe('https://api.example.com/orders');
    expect(har['queryString']).toEqual([{ name: 'expand', value: 'lines' }]);
    expect((har['headers'] as { name: string }[]).map((header) => header.name)).toEqual(['Content-Type', 'Accept-Encoding']);
    expect(har['postData']).toEqual({ mimeType: 'application/json', text: `{"note":"it's here"}` });
  });

  it('keeps a URL it cannot parse as written', () => {
    expect(harRequest(resolved({ url: '{{base}}/orders' }))['url']).toBe('{{base}}/orders');
  });
});

describe('generateCode', () => {
  it('has a unique key per target', () => {
    expect(new Set(CODE_TARGETS.map((target) => target.key)).size).toBe(CODE_TARGETS.length);
  });

  it('makes Python and fetch code through httpsnippet', async () => {
    const python = CODE_TARGETS.find((target) => target.key === 'python-requests')!;
    const fetchTarget = CODE_TARGETS.find((target) => target.key === 'js-fetch')!;
    expect(await generateCode(resolved(), python, false)).toContain('requests.post');
    expect(await generateCode(resolved(), fetchTarget, false)).toContain('fetch(');
  });
});
