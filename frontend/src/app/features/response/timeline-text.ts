import type { Exchange } from '@backend/domain';

/** A line of the exchange text: informational, sent or received. */
export interface TimelineLine {
  kind: 'info' | 'sent' | 'received';
  text: string;
}

const LABELS: Record<string, string> = {
  main: 'Request',
  redirect: 'Redirect',
  'oauth-token': 'OAuth 2.0 token request',
  'oauth-refresh': 'OAuth 2.0 token refresh',
  handshake: 'Auth handshake',
  script: 'Sent by a script',
};

/** The heading of an exchange block. */
export function exchangeLabel(exchange: Exchange): string {
  return LABELS[exchange.label] ?? exchange.label;
}

/** The lines of one exchange, as curl -v writes them. */
export function exchangeLines(exchange: Exchange): TimelineLine[] {
  const lines: TimelineLine[] = [];
  let url: URL | undefined;
  try {
    url = new URL(exchange.url);
  } catch {
    url = undefined;
  }
  const host = url?.host ?? exchange.url;
  if (exchange.proxy) lines.push({ kind: 'info', text: `Through the proxy ${exchange.proxy}` });
  if (exchange.timing.connectionReused) {
    lines.push({ kind: 'info', text: `Reused the connection to ${host}` });
  } else if (exchange.remoteAddress) {
    lines.push({ kind: 'info', text: `Connected to ${host} (${exchange.remoteAddress})` });
  }
  if (exchange.tls) {
    const leaf = exchange.tls.certificates?.[0];
    const validity = leaf ? `. Certificate valid until ${new Date(leaf.notAfter).toISOString().slice(0, 10)}` : '';
    lines.push({ kind: 'info', text: `${exchange.tls.version}, ${exchange.tls.cipherSuite}, ${exchange.protocol || ''}${validity}` });
  }
  if (exchange.clientCertificate) lines.push({ kind: 'info', text: `Presented the client certificate for ${exchange.clientCertificate}` });
  const path = url ? url.pathname + url.search : exchange.url;
  // The client speaks HTTP/1.1 unless HTTP/2 was negotiated; an older server
  // answering HTTP/1.0 does not change what was sent.
  const sentProtocol = exchange.protocol?.startsWith('HTTP/2') ? exchange.protocol : 'HTTP/1.1';
  lines.push({ kind: 'sent', text: `${exchange.method} ${path} ${sentProtocol}` });
  for (const header of exchange.requestHeaders ?? []) {
    lines.push({ kind: 'sent', text: `${header.name.toLowerCase()}: ${header.value}` });
  }
  if (exchange.requestBody) {
    lines.push({ kind: 'sent', text: '' });
    for (const line of exchange.requestBody.split('\n').slice(0, 200)) lines.push({ kind: 'sent', text: line });
  }
  if (exchange.failure) {
    lines.push({ kind: 'info', text: `Failed: ${exchange.failure.message}` });
    return lines;
  }
  if (exchange.status) {
    lines.push({ kind: 'received', text: `${exchange.protocol || 'HTTP/1.1'} ${exchange.status} ${exchange.statusText}` });
    for (const header of exchange.headers ?? []) lines.push({ kind: 'received', text: `${header.name}: ${header.value}` });
  }
  return lines;
}

/** The whole Timeline as text, for "Copy as text". */
export function timelineText(exchanges: Exchange[]): string {
  return exchanges
    .map((exchange) => {
      const prefix = { info: '* ', sent: '> ', received: '< ' };
      return [`# ${exchangeLabel(exchange)}`, ...exchangeLines(exchange).map((line) => prefix[line.kind] + line.text)].join('\n');
    })
    .join('\n\n');
}
