import {
  AuthMode,
  BodyType,
  ParameterKind,
  RequestType,
  type Auth,
  type Body,
  type KeyValue,
  type Parameter,
  type Request,
} from '@backend/domain';

/** The HTTP methods offered in the method menu. */
export const METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'];

/** A new, empty HTTP request. */
export function emptyRequest(name = 'Untitled', type: RequestType = RequestType.RequestHTTP): Request {
  return normalizeRequest({
    relativePath: '',
    name,
    type,
    sequence: 0,
    tags: [],
    method: type === RequestType.RequestGraphQL ? 'POST' : 'GET',
    url: '',
    parameters: [],
    headers: [],
    body: {
      type: type === RequestType.RequestGraphQL ? BodyType.BodyGraphQL : BodyType.BodyNone,
      text: '',
      form: [],
      file: null,
      query: '',
      variables: '',
    },
    auth: { mode: AuthMode.AuthInherit } as Auth,
    variables: { beforeRequest: [], fromResponse: [] },
    scripts: { beforeRequest: '', afterResponse: '', tests: '' },
    assertions: [],
    settings: {
      encodeUrl: null,
      followRedirects: null,
      maximumRedirects: null,
      timeoutMilliseconds: null,
      forwardAuthorization: null,
    },
    docs: '',
  });
}

/** Fills the nulls the backend sends for empty lists. */
export function normalizeRequest(request: Request): Request {
  const body: Body = {
    type: request.body?.type || BodyType.BodyNone,
    text: request.body?.text ?? '',
    form: (request.body?.form ?? []).map((field) => ({ ...field, files: field.files ?? [] })),
    file: request.body?.file ?? null,
    query: request.body?.query ?? '',
    variables: request.body?.variables ?? '',
  };
  return {
    ...request,
    type: request.type || RequestType.RequestHTTP,
    tags: request.tags ?? [],
    parameters: request.parameters ?? [],
    headers: request.headers ?? [],
    body,
    auth: request.auth?.mode ? request.auth : ({ mode: AuthMode.AuthInherit } as Auth),
    variables: {
      beforeRequest: request.variables?.beforeRequest ?? [],
      fromResponse: request.variables?.fromResponse ?? [],
    },
    scripts: request.scripts ?? { beforeRequest: '', afterResponse: '', tests: '' },
    assertions: request.assertions ?? [],
    settings: request.settings ?? {
      encodeUrl: null,
      followRedirects: null,
      maximumRedirects: null,
      timeoutMilliseconds: null,
      forwardAuthorization: null,
    },
    docs: request.docs ?? '',
  };
}

/** A deep copy, so a draft never shares lists with the saved request. */
export function cloneRequest(request: Request): Request {
  return structuredClone(request);
}

/** Whether two requests would save to the same file content. */
export function sameRequest(left: Request | undefined, right: Request | undefined): boolean {
  if (!left || !right) {
    return left === right;
  }
  return JSON.stringify(comparable(left)) === JSON.stringify(comparable(right));
}

function comparable(request: Request): unknown {
  const normalized = normalizeRequest(request);
  return { ...normalized, relativePath: '' };
}

/** The label of a method badge: DEL for DELETE, GQL for GraphQL. */
export function methodLabel(method: string, type?: RequestType | string): string {
  if (type === RequestType.RequestGraphQL) return 'GQL';
  if (type === RequestType.RequestWebSocket) return 'WS';
  if (type === RequestType.RequestGRPC) return 'gRPC';
  const upper = (method || 'GET').toUpperCase();
  if (upper === 'DELETE') return 'DEL';
  if (upper === 'OPTIONS') return 'OPT';
  return upper;
}

/** The CSS color variable of a method. */
export function methodColor(method: string, type?: RequestType | string): string {
  if (type === RequestType.RequestGraphQL) return 'var(--method-graphql)';
  switch ((method || 'GET').toUpperCase()) {
    case 'GET':
      return 'var(--method-get)';
    case 'POST':
      return 'var(--method-post)';
    case 'PUT':
      return 'var(--method-put)';
    case 'PATCH':
      return 'var(--method-patch)';
    case 'DELETE':
      return 'var(--method-delete)';
  }
  return 'var(--method-other)';
}

/** Splits a URL at its query string. */
export function splitURL(url: string): { base: string; query: string; fragment: string } {
  let rest = url;
  let fragment = '';
  const hash = rest.indexOf('#');
  if (hash >= 0) {
    fragment = rest.slice(hash);
    rest = rest.slice(0, hash);
  }
  const question = rest.indexOf('?');
  if (question < 0) {
    return { base: rest, query: '', fragment };
  }
  return { base: rest.slice(0, question), query: rest.slice(question + 1), fragment };
}

function decode(text: string): string {
  try {
    return decodeURIComponent(text.replace(/\+/g, ' '));
  } catch {
    return text;
  }
}

/** Reads the query string into parameter rows. */
export function queryRows(url: string): Parameter[] {
  const { query } = splitURL(url);
  if (!query) {
    return [];
  }
  return query
    .split('&')
    .filter((pair) => pair !== '')
    .map((pair) => {
      const equals = pair.indexOf('=');
      const name = equals < 0 ? pair : pair.slice(0, equals);
      const value = equals < 0 ? '' : pair.slice(equals + 1);
      return {
        name: name.includes('{{') ? name : decode(name),
        value: value.includes('{{') ? value : decode(value),
        description: '',
        disabled: false,
        kind: ParameterKind.ParameterQuery,
      };
    });
}

/** Writes the enabled query rows back into a URL. */
export function withQuery(url: string, rows: Parameter[]): string {
  const { base, fragment } = splitURL(url);
  const pairs = rows
    .filter((row) => row.kind === ParameterKind.ParameterQuery && !row.disabled && row.name !== '')
    .map((row) => (row.value === '' ? encodeQueryPart(row.name) : `${encodeQueryPart(row.name)}=${encodeQueryPart(row.value)}`));
  return pairs.length ? `${base}?${pairs.join('&')}${fragment}` : `${base}${fragment}`;
}

/** Encodes only what would break the query: & = # and spaces. */
function encodeQueryPart(text: string): string {
  return text.replace(/%(?![0-9A-Fa-f]{2})/g, '%25').replace(/&/g, '%26').replace(/=/g, '%3D').replace(/#/g, '%23').replace(/ /g, '%20');
}

/** The ":name" segments of a URL path. */
export function pathParameterNames(url: string): string[] {
  let path = splitURL(url).base;
  const scheme = path.indexOf('://');
  if (scheme >= 0) {
    path = path.slice(scheme + 3);
    const slash = path.indexOf('/');
    path = slash >= 0 ? path.slice(slash) : '';
  }
  const names: string[] = [];
  for (const match of path.matchAll(/\/:([A-Za-z0-9_.-]+)/g)) {
    names.push(match[1]);
  }
  return names;
}

/**
 * Applies a new URL: the query rows follow the query string (disabled rows
 * are kept), and the path rows follow the ":name" segments.
 */
export function applyURL(request: Request, url: string): Request {
  const existing = request.parameters ?? [];
  const query = queryRows(url);
  const disabled = existing.filter((row) => row.kind === ParameterKind.ParameterQuery && row.disabled);
  const described = new Map(existing.map((row) => [`${row.kind}:${row.name}`, row.description]));
  const queryWithDescriptions = query.map((row) => ({ ...row, description: described.get(`query:${row.name}`) ?? '' }));
  const paths = pathParameterNames(url).map((name) => {
    const previous = existing.find((row) => row.kind === ParameterKind.ParameterPath && row.name === name);
    return previous ?? { name, value: '', description: '', disabled: false, kind: ParameterKind.ParameterPath };
  });
  return { ...request, url, parameters: [...queryWithDescriptions, ...disabled, ...paths] };
}

/** Applies new query rows: the URL's query string follows them. */
export function applyQueryRows(request: Request, rows: Parameter[]): Request {
  const paths = (request.parameters ?? []).filter((row) => row.kind === ParameterKind.ParameterPath);
  return { ...request, url: withQuery(request.url, rows), parameters: [...rows, ...paths] };
}

/** Applies new path rows. */
export function applyPathRows(request: Request, rows: Parameter[]): Request {
  const query = (request.parameters ?? []).filter((row) => row.kind === ParameterKind.ParameterQuery);
  return { ...request, parameters: [...query, ...rows] };
}

/** A key-value row, empty. */
export function emptyRow(): KeyValue {
  return { name: '', value: '', description: '', disabled: false };
}

/** The display name of an auth mode. */
export const AUTH_MODE_LABELS: Record<string, string> = {
  [AuthMode.AuthInherit]: 'Inherit',
  [AuthMode.AuthNone]: 'No auth',
  [AuthMode.AuthBasic]: 'Basic',
  [AuthMode.AuthBearer]: 'Bearer token',
  [AuthMode.AuthAPIKey]: 'API key',
  [AuthMode.AuthDigest]: 'Digest',
  [AuthMode.AuthOAuth2]: 'OAuth 2.0',
  [AuthMode.AuthAWS]: 'AWS Signature v4',
  [AuthMode.AuthNTLM]: 'NTLM',
  [AuthMode.AuthWSSE]: 'WSSE',
};

/** The display name of a body type. */
export const BODY_TYPE_LABELS: Record<string, string> = {
  [BodyType.BodyNone]: 'No body',
  [BodyType.BodyJSON]: 'JSON',
  [BodyType.BodyXML]: 'XML',
  [BodyType.BodyText]: 'Text',
  [BodyType.BodySPARQL]: 'SPARQL',
  [BodyType.BodyFormURLEncoded]: 'Form URL encoded',
  [BodyType.BodyMultipartForm]: 'Multipart form',
  [BodyType.BodyBinaryFile]: 'File or binary',
};

/** Human size: 1.2 KB. */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  const units = ['KB', 'MB', 'GB'];
  let value = bytes / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${value < 10 ? value.toFixed(1) : Math.round(value)} ${units[unit]}`;
}

/** Human duration: 184 ms, 2.9 s. */
export function formatDuration(milliseconds: number): string {
  if (milliseconds < 1) return '<1 ms';
  if (milliseconds < 1000) return `${Math.round(milliseconds)} ms`;
  if (milliseconds < 60000) return `${(milliseconds / 1000).toFixed(1)} s`;
  return `${Math.floor(milliseconds / 60000)} min ${Math.round((milliseconds % 60000) / 1000)} s`;
}

/** The tone of a status code: 2xx success, 3xx info, 4xx warning, else danger. */
export function statusTone(status: number | undefined): 'success' | 'info' | 'warning' | 'danger' {
  if (!status) return 'danger';
  if (status < 300) return 'success';
  if (status < 400) return 'info';
  if (status < 500) return 'warning';
  return 'danger';
}
