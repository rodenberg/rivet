import { Component, computed, effect, inject, input, output, signal } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { AuthMode, type Auth, type OAuth2Auth } from '@backend/domain';
import { Service as Sending, type InheritedAuth } from '@backend/features/sending';
import { Service as OAuth, type TokenInfo } from '@backend/features/oauth';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { ToastStore } from '@core/notifications/toast-store';
import { AUTH_MODE_LABELS } from '@core/requests/request-model';
import { SelectMenu, type SelectMenuOption } from '@shared/select-menu';
import { VariableField } from '@shared/editor/variable-field';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { copyText } from '@shared/clipboard';
import { SecretHelper } from './secret-helper';

/** A field of an auth form. */
interface AuthField {
  key: string;
  label: string;
  secret?: boolean;
  wide?: boolean;
  placeholder?: string;
}

const FIELDS: Record<string, AuthField[]> = {
  [AuthMode.AuthBasic]: [{ key: 'username', label: 'Username' }, { key: 'password', label: 'Password', secret: true }],
  [AuthMode.AuthDigest]: [{ key: 'username', label: 'Username' }, { key: 'password', label: 'Password', secret: true }],
  [AuthMode.AuthWSSE]: [{ key: 'username', label: 'Username' }, { key: 'password', label: 'Password', secret: true }],
  [AuthMode.AuthBearer]: [{ key: 'token', label: 'Token', secret: true, wide: true }],
  [AuthMode.AuthNTLM]: [{ key: 'username', label: 'Username' }, { key: 'password', label: 'Password', secret: true }, { key: 'domain', label: 'Domain' }],
  [AuthMode.AuthAWS]: [
    { key: 'accessKeyId', label: 'Access key ID' },
    { key: 'secretAccessKey', label: 'Secret access key', secret: true },
    { key: 'sessionToken', label: 'Session token', secret: true, wide: true },
    { key: 'service', label: 'Service', placeholder: 'execute-api' },
    { key: 'region', label: 'Region', placeholder: 'us-east-1' },
    { key: 'profileName', label: 'Profile name', placeholder: 'From ~/.aws/credentials' },
  ],
};

/** Which part of the auth object a mode's fields live in. */
const SECTIONS: Record<string, keyof Auth> = {
  [AuthMode.AuthBasic]: 'basic',
  [AuthMode.AuthDigest]: 'digest',
  [AuthMode.AuthWSSE]: 'wsse',
  [AuthMode.AuthBearer]: 'bearer',
  [AuthMode.AuthNTLM]: 'ntlm',
  [AuthMode.AuthAWS]: 'aws',
  [AuthMode.AuthAPIKey]: 'apiKey',
  [AuthMode.AuthOAuth2]: 'oauth2',
};

const DEFAULT_OAUTH: OAuth2Auth = {
  grantType: 'client_credentials',
  callbackUrl: '',
  authorizationUrl: '',
  accessTokenUrl: '',
  refreshTokenUrl: '',
  clientId: '',
  clientSecret: '',
  scope: '',
  state: '',
  usePkce: false,
  username: '',
  password: '',
  credentialsPlacement: 'body',
  tokenIdentifier: 'credentials',
  tokenSource: 'access_token',
  tokenPlacement: 'header',
  tokenHeaderPrefix: 'Bearer',
  tokenQueryKey: 'access_token',
  autoFetch: true,
  autoRefresh: false,
  additionalParameters: { authorization: [], token: [], refresh: [] },
};

/**
 * The auth of a request, folder or collection: the mode and its fields.
 * Every field takes variables. OAuth 2.0 shows its token box.
 */
@Component({
  selector: 'app-auth-form',
  imports: [SelectMenu, VariableField, Icon, IconButton, NgTemplateOutlet],
  template: `
    <div class="mode">
      <app-select-menu label="Auth mode" [options]="modes()" [value]="auth().mode" (valueChange)="setMode($event)" />
      <span class="muted">{{ modeNote() }}</span>
    </div>
    @switch (auth().mode) {
      @case ('inherit') {}
      @case ('none') {}
      @case ('apikey') {
        <div class="form-grid">
          <label class="field"><span class="field-label">Key</span><app-variable-field label="Key" [value]="section('key')" placeholder="X-API-Key" (valueChange)="setField('key', $event)" /></label>
          <label class="field"><span class="field-label">Value</span><app-variable-field label="Value" [masked]="!reveal()" [value]="section('value')" (valueChange)="setField('value', $event)" /></label>
          <label class="field"><span class="field-label">Add to</span>
            <select class="text-input" [value]="section('placement') || 'header'" (change)="setField('placement', $any($event.target).value)">
              <option value="header">A header</option>
              <option value="query">A query parameter</option>
            </select>
          </label>
        </div>
        @if (literal(section('value'))) {
          <ng-container *ngTemplateOutlet="secretNote; context: { key: 'value' }" />
        }
      }
      @case ('oauth2') {
        <div class="form-grid">
          <label class="field"><span class="field-label">Grant type</span>
            <select class="text-input" [value]="oauth().grantType" (change)="setOAuth({ grantType: $any($event.target).value })">
              <option value="client_credentials">Client credentials</option>
              <option value="authorization_code">Authorization code</option>
              <option value="password">Password credentials</option>
            </select>
          </label>
          <label class="field"><span class="field-label">Send the credentials</span>
            <select class="text-input" [value]="oauth().credentialsPlacement" (change)="setOAuth({ credentialsPlacement: $any($event.target).value })">
              <option value="body">In the request body</option>
              <option value="basic_auth_header">As a Basic auth header</option>
            </select>
          </label>
          @if (oauth().grantType === 'authorization_code') {
            <label class="field wide"><span class="field-label">Authorization URL</span><app-variable-field label="Authorization URL" [value]="oauth().authorizationUrl" (valueChange)="setOAuth({ authorizationUrl: $event })" /></label>
            <label class="field"><span class="field-label">Callback URL</span><app-variable-field label="Callback URL" [value]="oauth().callbackUrl" placeholder="http://127.0.0.1:53682/callback" (valueChange)="setOAuth({ callbackUrl: $event })" /></label>
            <label class="check-row field"><span>Use PKCE</span><input type="checkbox" class="switch" [checked]="oauth().usePkce" (change)="setOAuth({ usePkce: $any($event.target).checked })" /></label>
          }
          <label class="field wide"><span class="field-label">Access token URL</span><app-variable-field label="Access token URL" [value]="oauth().accessTokenUrl" (valueChange)="setOAuth({ accessTokenUrl: $event })" /></label>
          <label class="field"><span class="field-label">Client ID</span><app-variable-field label="Client ID" [value]="oauth().clientId" (valueChange)="setOAuth({ clientId: $event })" /></label>
          <label class="field"><span class="field-label">Client secret</span><app-variable-field label="Client secret" [masked]="!reveal()" [value]="oauth().clientSecret" (valueChange)="setOAuth({ clientSecret: $event })" /></label>
          @if (oauth().grantType === 'password') {
            <label class="field"><span class="field-label">Username</span><app-variable-field label="Username" [value]="oauth().username" (valueChange)="setOAuth({ username: $event })" /></label>
            <label class="field"><span class="field-label">Password</span><app-variable-field label="Password" [masked]="!reveal()" [value]="oauth().password" (valueChange)="setOAuth({ password: $event })" /></label>
          }
          <label class="field"><span class="field-label">Scope</span><app-variable-field label="Scope" [value]="oauth().scope" (valueChange)="setOAuth({ scope: $event })" /></label>
          <label class="field"><span class="field-label">Add the token to</span>
            <select class="text-input" [value]="oauth().tokenPlacement" (change)="setOAuth({ tokenPlacement: $any($event.target).value })">
              <option value="header">Header, with the prefix {{ oauth().tokenHeaderPrefix || 'none' }}</option>
              <option value="url">The URL, as {{ oauth().tokenQueryKey }}</option>
            </select>
          </label>
          <label class="field"><span class="field-label">Token ID</span><input class="text-input monospace" [value]="oauth().tokenIdentifier" (input)="setOAuth({ tokenIdentifier: $any($event.target).value })" /></label>
          <label class="field"><span class="field-label">Use the</span>
            <select class="text-input" [value]="oauth().tokenSource" (change)="setOAuth({ tokenSource: $any($event.target).value })">
              <option value="access_token">Access token</option>
              <option value="id_token">ID token</option>
            </select>
          </label>
          <label class="field"><span class="field-label">Header prefix</span><input class="text-input monospace" [value]="oauth().tokenHeaderPrefix" (input)="setOAuth({ tokenHeaderPrefix: $any($event.target).value })" /></label>
          <label class="field"><span class="field-label">Refresh token URL</span><app-variable-field label="Refresh token URL" [value]="oauth().refreshTokenUrl" placeholder="The access token URL" (valueChange)="setOAuth({ refreshTokenUrl: $event })" /></label>
        </div>
        <div class="token-box">
          <app-icon name="key" [size]="20" />
          <div class="token">
            <strong>Access token</strong>
            @if (token()?.present) {
              <span class="monospace muted">{{ token()?.preview }}</span>
            } @else {
              <span class="muted">No token yet.</span>
            }
          </div>
          @if (token()?.present) {
            <app-icon-button icon="copy" label="Copy the token" [size]="14" (pressed)="copyToken()" />
            <span class="chip" [class.success]="!token()?.expired" [class.danger]="token()?.expired">{{ validity() }}</span>
          }
          <button class="button small" type="button" [disabled]="fetching()" (click)="fetchToken()">{{ fetching() ? 'Getting…' : 'Get a new token' }}</button>
          <button class="button ghost small" type="button" [disabled]="!token()?.present" (click)="clearToken()">Clear</button>
        </div>
        <div class="switches">
          <label class="check-row"><input type="checkbox" class="switch" [checked]="oauth().autoFetch" (change)="setOAuth({ autoFetch: $any($event.target).checked })" /><span>Fetch a token when there is none</span></label>
          <label class="check-row"><input type="checkbox" class="switch" [checked]="oauth().autoRefresh" (change)="setOAuth({ autoRefresh: $any($event.target).checked })" /><span>Refresh when it expires</span></label>
        </div>
      }
      @default {
        <div class="form-grid">
          @for (field of fields(); track field.key) {
            <label class="field" [class.wide]="field.wide">
              <span class="field-label">{{ field.label }}</span>
              <app-variable-field [label]="field.label" [masked]="!!field.secret && !reveal()" [placeholder]="field.placeholder ?? ''" [value]="section(field.key)" (valueChange)="setField(field.key, $event)" />
              @if (field.secret && literal(section(field.key))) {
                <ng-container *ngTemplateOutlet="secretNote; context: { key: field.key }" />
              }
            </label>
          }
        </div>
      }
    }
    @if (hasSecrets()) {
      <button class="link-button reveal" type="button" (click)="reveal.set(!reveal())"><app-icon [name]="reveal() ? 'hide' : 'show'" [size]="14" /> {{ reveal() ? 'Hide' : 'Show' }} the secret fields</button>
    }
    <ng-template #secretNote let-key="key">
      <span class="secret-note">This is plain text in the file. <button class="link-button" type="button" (click)="saveAsSecret(key)">Save as a secret variable</button></span>
    </ng-template>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-6);
    }
    .mode {
      display: flex;
      align-items: center;
      gap: var(--space-5);
      font-size: var(--text-sm);
    }
    .form-grid .field.wide {
      grid-column: 1 / -1;
    }
    .token-box {
      display: flex;
      align-items: center;
      gap: var(--space-5);
      padding: var(--space-5) var(--space-6);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-surface);
    }
    .token-box > app-icon {
      color: var(--color-accent);
    }
    .token {
      display: flex;
      flex: 1;
      flex-direction: column;
      min-width: 0;
      gap: var(--space-1);
    }
    .token .monospace {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .switches {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-7);
    }
    .switches .check-row {
      justify-content: flex-start;
      gap: var(--space-4);
    }
    .chip.danger {
      color: var(--color-danger);
    }
    .chip.success {
      color: var(--color-success);
    }
    .secret-note {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
    .secret-note .link-button {
      color: var(--color-accent);
      font-size: var(--text-xs);
    }
    .reveal {
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
      align-self: flex-start;
    }
  `,
})
export class AuthForm {
  readonly auth = input.required<Auth>();
  readonly collectionIdentifier = input('');
  readonly relativePath = input('');
  /** Whether "Inherit" is offered: not for a collection. */
  readonly inheritable = input(true);
  readonly authChange = output<Auth>();

  private readonly toasts = inject(ToastStore);
  private readonly secrets = inject(SecretHelper);
  protected readonly reveal = signal(false);
  protected readonly fetching = signal(false);
  protected readonly token = signal<TokenInfo | undefined>(undefined);
  protected readonly inherited = signal<InheritedAuth | undefined>(undefined);
  private readonly tokenVersion = signal(0);

  protected readonly modes = computed<SelectMenuOption<AuthMode>[]>(() =>
    Object.entries(AUTH_MODE_LABELS)
      .filter(([mode]) => this.inheritable() || mode !== AuthMode.AuthInherit)
      .map(([value, label]) => ({ value: value as AuthMode, label })),
  );
  protected readonly fields = computed(() => FIELDS[this.auth().mode] ?? []);
  protected readonly oauth = computed(() => ({ ...DEFAULT_OAUTH, ...(this.auth().oauth2 ?? {}) }));
  protected readonly hasSecrets = computed(() => this.auth().mode !== AuthMode.AuthInherit && this.auth().mode !== AuthMode.AuthNone);
  protected readonly modeNote = computed(() => {
    switch (this.auth().mode) {
      case AuthMode.AuthInherit: {
        const inherited = this.inherited();
        if (!inherited?.source || inherited.mode === AuthMode.AuthNone) return 'Nothing to inherit: no folder or collection above sets auth.';
        return `${AUTH_MODE_LABELS[inherited.mode] ?? inherited.mode} from the ${inherited.source}.`;
      }
      case AuthMode.AuthNone:
        return 'No auth, and nothing inherited.';
      case AuthMode.AuthDigest:
        return 'The first request gets the challenge and the second answers it. Both are in the Timeline.';
      case AuthMode.AuthNTLM:
        return 'The handshake uses one connection and appears in the Timeline.';
    }
    return '';
  });
  protected readonly validity = computed(() => {
    const token = this.token();
    if (!token?.expiresAt) return 'No expiry';
    const minutes = Math.round((new Date(token.expiresAt).getTime() - Date.now()) / 60000);
    if (minutes <= 0) return 'Expired';
    return minutes < 120 ? `Valid for ${minutes} min` : `Valid for ${Math.round(minutes / 60)} h`;
  });

  constructor() {
    effect(() => {
      const collection = this.collectionIdentifier();
      const path = this.relativePath();
      if (this.auth().mode === AuthMode.AuthInherit) {
        void Sending.InheritedAuth(collection, path).then((inherited) => this.inherited.set(inherited), () => undefined);
      }
    });
    effect(() => {
      this.tokenVersion();
      if (this.auth().mode !== AuthMode.AuthOAuth2) return;
      void OAuth.Info(this.collectionIdentifier(), this.oauth().tokenIdentifier || 'credentials').then((info) => this.token.set(info));
    });
    onRuntimeEvent('oauth:token-changed', () => this.tokenVersion.update((value) => value + 1));
  }

  protected section(key: string): string {
    const part = SECTIONS[this.auth().mode];
    const values = (part ? this.auth()[part] : undefined) as Record<string, string> | undefined | null;
    return values?.[key] ?? '';
  }

  protected literal(value: string): boolean {
    return value.trim() !== '' && !value.includes('{{');
  }

  protected setMode(mode: AuthMode): void {
    const auth: Auth = { ...this.auth(), mode };
    const part = SECTIONS[mode];
    if (part === 'oauth2' && !auth.oauth2) auth.oauth2 = { ...DEFAULT_OAUTH };
    if (part === 'apiKey' && !auth.apiKey) auth.apiKey = { key: '', value: '', placement: 'header' };
    this.authChange.emit(auth);
  }

  protected setField(key: string, value: string): void {
    const part = SECTIONS[this.auth().mode];
    if (!part) return;
    const current = (this.auth()[part] ?? {}) as object;
    this.authChange.emit({ ...this.auth(), [part]: { ...current, [key]: value } });
  }

  protected setOAuth(change: Partial<OAuth2Auth>): void {
    this.authChange.emit({ ...this.auth(), oauth2: { ...this.oauth(), ...change } });
  }

  protected async saveAsSecret(key: string): Promise<void> {
    const placeholder = await this.secrets.saveAsSecret(this.section(key), key === 'token' ? 'token' : key === 'value' ? 'apiKey' : key);
    if (placeholder) this.setField(key, placeholder);
  }

  protected async fetchToken(): Promise<void> {
    this.fetching.set(true);
    try {
      await Sending.FetchToken(this.collectionIdentifier(), this.relativePath(), this.auth());
      this.toasts.show('A new token is cached.', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    } finally {
      this.fetching.set(false);
      this.tokenVersion.update((value) => value + 1);
    }
  }

  protected async clearToken(): Promise<void> {
    await OAuth.Clear(this.collectionIdentifier(), this.oauth().tokenIdentifier || 'credentials');
    this.tokenVersion.update((value) => value + 1);
  }

  protected async copyToken(): Promise<void> {
    await copyText(await OAuth.CopyToken(this.collectionIdentifier(), this.oauth().tokenIdentifier || 'credentials'));
    this.toasts.show('The token is copied.', 'success');
  }
}
