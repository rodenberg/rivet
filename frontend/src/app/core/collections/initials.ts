/** Two letters for a collection's badge: "Sage Intacct REST API" is "SI". */
export function initialsOf(name: string): string {
  const words = name.split(/[^\p{L}\p{N}]+/u).filter(Boolean);
  if (!words.length) return '?';
  const letters = words.length === 1 ? [...words[0]].slice(0, 2) : [[...words[0]][0], [...words[1]][0]];
  return letters.map((letter, index) => (index === 0 || words.length > 1 ? letter.toUpperCase() : letter.toLowerCase())).join('');
}
