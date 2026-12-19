import { Injectable, inject } from '@angular/core';
import { Service as Environments } from '@backend/features/environments';
import { ValueType } from '@backend/domain';
import { EnvironmentsStore } from '@core/environments/environments-store';
import { TextPromptStore } from '@core/dialogs/text-prompt-store';
import { ToastStore } from '@core/notifications/toast-store';

/**
 * "Save as a secret variable": puts a literal password or token in the
 * environment in use as a secret and returns the {{name}} to use instead.
 */
@Injectable({ providedIn: 'root' })
export class SecretHelper {
  private readonly environments = inject(EnvironmentsStore);
  private readonly prompts = inject(TextPromptStore);
  private readonly toasts = inject(ToastStore);

  async saveAsSecret(value: string, suggestedName: string): Promise<string | undefined> {
    const environment = this.environments.active();
    if (!environment) {
      this.toasts.show('Pick an environment first; the secret goes into it.', 'warning');
      this.environments.openDialog();
      return undefined;
    }
    const name = await this.prompts.ask({
      title: 'Save as a secret variable',
      label: `Variable name in ${environment.name}`,
      value: suggestedName,
      confirmLabel: 'Save in the Keychain',
      monospace: true,
      validate: (text) => (/^[A-Za-z0-9_.-]+$/.test(text.trim()) ? undefined : 'Use letters, digits, "_", "-" and "." only.'),
    });
    if (!name) return undefined;
    try {
      const current = await Environments.Read(environment.collectionIdentifier, environment.name);
      const variables = (current.variables ?? []).filter((variable) => variable.name !== name);
      variables.push({ name, value, type: ValueType.ValueString, secret: true, disabled: false, description: '', secretSet: false, secretChanged: true });
      await Environments.Save(environment.collectionIdentifier, environment.name, { ...current, variables });
      this.toasts.show(`${name} is saved in the Keychain.`, 'success');
      return `{{${name}}}`;
    } catch (error) {
      this.toasts.showFailure(error);
      return undefined;
    }
  }
}
