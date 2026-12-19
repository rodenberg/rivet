import { describe, expect, it } from 'vitest';
import { ValueType, type EnvironmentVariable } from '@backend/domain';
import { looksSecret, plainSecrets } from './looks-secret';

const variable = (name: string, value: string, secret = false): EnvironmentVariable => ({ name, value, secret, type: ValueType.ValueString, disabled: false, description: '', secretSet: false, secretChanged: false });

describe('looksSecret', () => {
  it('knows names of passwords, tokens and keys', () => {
    for (const name of ['sender_password', 'user_password', 'clientSecret', 'client_secret_value', 'accessToken', 'refresh_token', 'apiKey', 'x-api-key', 'PRIVATE_KEY', 'db_pwd', 'passphrase']) {
      expect(looksSecret(name), name).toBe(true);
    }
  });

  it('leaves ordinary names alone', () => {
    for (const name of ['endpoint_url', 'sender_id', 'company_id', 'accessTokenUrl', 'token_endpoint', 'key', 'publicKey', 'passengerCount', 'baseUrl']) {
      expect(looksSecret(name), name).toBe(false);
    }
  });
});

describe('plainSecrets', () => {
  it('finds those with a value in plain text', () => {
    expect(plainSecrets([variable('url', 'x'), variable('password', 'x'), variable('token', ''), variable('apiKey', 'x', true), variable('secret', '{{other}}'), variable('user_password', 'y')])).toEqual([1, 5]);
  });
});
