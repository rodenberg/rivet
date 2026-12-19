import { describe, expect, it } from 'vitest';
import type { Exchange } from '@backend/domain';
import { exchangeLabel, exchangeLines, timelineText } from './timeline-text';

function exchange(partial: Partial<Exchange> = {}): Exchange {
  return {
    label: 'main',
    method: 'GET',
    url: 'https://api.example.com/orders?limit=2',
    protocol: 'HTTP/1.1',
    requestHeaders: [{ name: 'Accept', value: '*/*' }],
    requestBody: '',
    status: 200,
    statusText: 'OK',
    headers: [{ name: 'Content-Type', value: 'application/json' }],
    remoteAddress: '93.184.216.34:443',
    proxy: '',
    tls: null,
    timing: { dnsLookup: 1, connection: 2, tlsHandshake: 3, requestSent: 0, waiting: 10, download: 1, total: 17, connectionReused: false },
    failure: null,
    clientCertificate: '',
    ...partial,
  } as Exchange;
}

describe('exchangeLines', () => {
  it('writes the connection, request and response like curl -v', () => {
    expect(exchangeLines(exchange()).map((line) => `${line.kind}|${line.text}`)).toEqual([
      'info|Connected to api.example.com (93.184.216.34:443)',
      'sent|GET /orders?limit=2 HTTP/1.1',
      'sent|accept: */*',
      'received|HTTP/1.1 200 OK',
      'received|Content-Type: application/json',
    ]);
  });

  it('sends HTTP/1.1 even when the server answers HTTP/1.0, and keeps HTTP/2', () => {
    expect(exchangeLines(exchange({ protocol: 'HTTP/1.0' }))[1].text).toBe('GET /orders?limit=2 HTTP/1.1');
    expect(exchangeLines(exchange({ protocol: 'HTTP/2.0' }))[1].text).toBe('GET /orders?limit=2 HTTP/2.0');
  });

  it('says when the connection was reused, and stops at a failure', () => {
    const lines = exchangeLines(exchange({ timing: { ...exchange().timing, connectionReused: true }, status: 0, failure: { kind: 'network', message: 'connection reset', action: '' } }));
    expect(lines[0].text).toBe('Reused the connection to api.example.com');
    expect(lines.at(-1)).toEqual({ kind: 'info', text: 'Failed: connection reset' });
  });

  it('shows the TLS details and the request body', () => {
    const lines = exchangeLines(
      exchange({
        method: 'POST',
        requestBody: '{"a":1}',
        tls: { version: 'TLS 1.3', cipherSuite: 'TLS_AES_128_GCM_SHA256', serverName: 'api.example.com', certificates: [{ subject: 'CN=api', issuer: 'CN=ca', notBefore: '2026-01-01T00:00:00Z', notAfter: '2027-03-01T00:00:00Z', fingerprint: 'ab' }] },
      } as Partial<Exchange>),
    );
    expect(lines[1].text).toBe('TLS 1.3, TLS_AES_128_GCM_SHA256, HTTP/1.1. Certificate valid until 2027-03-01');
    expect(lines.map((line) => line.text)).toContain('{"a":1}');
  });
});

describe('timelineText', () => {
  it('labels each exchange and prefixes the lines', () => {
    const text = timelineText([exchange({ label: 'redirect', status: 302, statusText: 'Found', headers: [] }), exchange()]);
    expect(text.split('\n\n')).toHaveLength(2);
    expect(text).toMatch(/^# Redirect\n\* Connected/);
    expect(text).toContain('> GET /orders?limit=2 HTTP/1.1');
    expect(text).toContain('< HTTP/1.1 302 Found');
    expect(exchangeLabel(exchange({ label: 'oauth-token' }))).toBe('OAuth 2.0 token request');
    expect(exchangeLabel(exchange({ label: 'custom' }))).toBe('custom');
  });
});
