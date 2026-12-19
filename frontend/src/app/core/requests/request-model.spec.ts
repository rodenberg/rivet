import { describe, expect, it } from 'vitest';
import { ParameterKind, RequestType, type Parameter, type Request } from '@backend/domain';
import {
  applyPathRows,
  applyQueryRows,
  applyURL,
  emptyRequest,
  formatBytes,
  formatDuration,
  methodColor,
  methodLabel,
  normalizeRequest,
  pathParameterNames,
  queryRows,
  sameRequest,
  splitURL,
  statusTone,
  withQuery,
} from './request-model';

const query = (name: string, value: string, disabled = false): Parameter => ({ name, value, description: '', disabled, kind: ParameterKind.ParameterQuery });

describe('emptyRequest', () => {
  it('makes a GET with no body for HTTP', () => {
    const request = emptyRequest('Orders');
    expect(request.name).toBe('Orders');
    expect(request.method).toBe('GET');
    expect(request.body.type).toBe('none');
    expect(request.auth.mode).toBe('inherit');
  });

  it('makes a POST with a GraphQL body for GraphQL', () => {
    const request = emptyRequest('Query', RequestType.RequestGraphQL);
    expect(request.method).toBe('POST');
    expect(request.body.type).toBe('graphql');
  });
});

describe('normalizeRequest', () => {
  it('fills the lists the backend sends as null', () => {
    const raw = { ...emptyRequest(), parameters: null, headers: null, tags: null, assertions: null, body: null, auth: null } as unknown as Request;
    const request = normalizeRequest(raw);
    expect(request.parameters).toEqual([]);
    expect(request.headers).toEqual([]);
    expect(request.tags).toEqual([]);
    expect(request.assertions).toEqual([]);
    expect(request.body.form).toEqual([]);
    expect(request.auth.mode).toBe('inherit');
  });
});

describe('sameRequest', () => {
  it('ignores the path and the null versus empty list difference', () => {
    const left = emptyRequest();
    const right = { ...emptyRequest(), relativePath: 'other.yml', headers: null } as unknown as Request;
    expect(sameRequest(left, right)).toBe(true);
  });

  it('sees an edit', () => {
    expect(sameRequest(emptyRequest(), { ...emptyRequest(), url: 'https://example.com' })).toBe(false);
  });

  it('treats two missing requests as the same', () => {
    expect(sameRequest(undefined, undefined)).toBe(true);
    expect(sameRequest(emptyRequest(), undefined)).toBe(false);
  });
});

describe('method badges', () => {
  it('shortens long methods and names GraphQL', () => {
    expect(methodLabel('delete')).toBe('DEL');
    expect(methodLabel('OPTIONS')).toBe('OPT');
    expect(methodLabel('POST', RequestType.RequestGraphQL)).toBe('GQL');
    expect(methodLabel('')).toBe('GET');
  });

  it('colors by method, with a fallback', () => {
    expect(methodColor('get')).toBe('var(--method-get)');
    expect(methodColor('PROPFIND')).toBe('var(--method-other)');
    expect(methodColor('POST', RequestType.RequestGraphQL)).toBe('var(--method-graphql)');
  });
});

describe('URLs and query rows', () => {
  it('splits the query and the fragment', () => {
    expect(splitURL('https://a.test/x?b=1#top')).toEqual({ base: 'https://a.test/x', query: 'b=1', fragment: '#top' });
    expect(splitURL('https://a.test/x')).toEqual({ base: 'https://a.test/x', query: '', fragment: '' });
  });

  it('reads query rows, decoding values but keeping variables', () => {
    const rows = queryRows('https://a.test/?q=hello%20world&page={{page}}&flag');
    expect(rows.map((row) => [row.name, row.value])).toEqual([
      ['q', 'hello world'],
      ['page', '{{page}}'],
      ['flag', ''],
    ]);
  });

  it('writes enabled rows back, encoding only what breaks the query', () => {
    const url = withQuery('https://a.test/x#top', [query('q', 'a&b'), query('off', '1', true), query('page', '{{page}}'), query('flag', '')]);
    expect(url).toBe('https://a.test/x?q=a%26b&page={{page}}&flag#top');
  });

  it('drops the question mark when no row is left', () => {
    expect(withQuery('https://a.test/x?q=1', [])).toBe('https://a.test/x');
  });

  it('finds path parameters after the host only', () => {
    expect(pathParameterNames('https://a.test:8443/orders/:orderId/items/:item_id?x=:no')).toEqual(['orderId', 'item_id']);
    expect(pathParameterNames('{{base}}/users/:id')).toEqual(['id']);
  });
});

describe('applying edits', () => {
  it('keeps disabled rows, descriptions and path values when the URL changes', () => {
    const start: Request = {
      ...emptyRequest(),
      url: 'https://a.test/orders/:id?q=1',
      parameters: [
        { ...query('q', '1'), description: 'The search' },
        query('old', 'x', true),
        { name: 'id', value: '42', description: '', disabled: false, kind: ParameterKind.ParameterPath },
      ],
    };
    const next = applyURL(start, 'https://a.test/orders/:id/lines/:line?q=2');
    expect(next.parameters!.map((row) => [row.kind, row.name, row.value, row.disabled, row.description])).toEqual([
      ['query', 'q', '2', false, 'The search'],
      ['query', 'old', 'x', true, ''],
      ['path', 'id', '42', false, ''],
      ['path', 'line', '', false, ''],
    ]);
  });

  it('rewrites the URL from the query rows and keeps the path rows', () => {
    const start = applyURL(emptyRequest(), 'https://a.test/orders/:id');
    const next = applyQueryRows(start, [query('limit', '10')]);
    expect(next.url).toBe('https://a.test/orders/:id?limit=10');
    expect(next.parameters!.filter((row) => row.kind === 'path').map((row) => row.name)).toEqual(['id']);
  });

  it('replaces the path rows and keeps the query rows', () => {
    const start = applyURL(emptyRequest(), 'https://a.test/orders/:id?limit=10');
    const next = applyPathRows(start, [{ name: 'id', value: '7', description: '', disabled: false, kind: ParameterKind.ParameterPath }]);
    expect(next.parameters!.map((row) => `${row.kind}:${row.name}=${row.value}`)).toEqual(['query:limit=10', 'path:id=7']);
  });
});

describe('formatting', () => {
  it('formats sizes', () => {
    expect(formatBytes(512)).toMatch(/^512 B$/);
    expect(formatBytes(2048)).toMatch(/^2(\.0)? KB$/);
    expect(formatBytes(5 * 1024 * 1024)).toMatch(/^5(\.0)? MB$/);
  });

  it('formats durations, including under a millisecond', () => {
    expect(formatDuration(0.4)).toBe('<1 ms');
    expect(formatDuration(212.4)).toBe('212 ms');
    expect(formatDuration(1500)).toBe('1.5 s');
    expect(formatDuration(125000)).toBe('2 min 5 s');
  });

  it('gives a tone per status class', () => {
    expect(statusTone(204)).toBe('success');
    expect(statusTone(302)).toBe('info');
    expect(statusTone(404)).toBe('warning');
    expect(statusTone(503)).toBe('danger');
    expect(statusTone(undefined)).toBe('danger');
  });
});
