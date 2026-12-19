/** "run:12" gives ["run", "12"]. */
export function splitTarget(target: string): [string, string] {
  const index = target.indexOf(':');
  return index < 0 ? [target, ''] : [target.slice(0, index), target.slice(index + 1)];
}
