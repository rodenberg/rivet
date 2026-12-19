import type { EnvironmentVariable } from '@backend/domain';

const SECRET_NAME = /pass(word|wd|phrase|code)?$|^pwd$|[_-]pwd$|secret|credential|token$|(api|access|private|signing|encryption|subscription)[_-]?key$/i;

/**
 * Whether a variable's name says it holds a password, a token or a key, as
 * exports from Postman often do without marking them secret.
 */
export function looksSecret(name: string): boolean {
  return SECRET_NAME.test(name.trim());
}

/** The variables saved as plain text that look like secrets. */
export function plainSecrets(variables: EnvironmentVariable[]): number[] {
  return variables.flatMap((variable, index) => (!variable.secret && variable.value !== '' && !/^\{\{[^{}]+\}\}$/.test(variable.value) && looksSecret(variable.name) ? [index] : []));
}
