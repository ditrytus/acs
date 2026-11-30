/**
 * Returns the headings of the changelog entries that have no line starting
 * with "Adopt:". An entry starts at a "## " heading and ends at the next one.
 */
export function entriesWithoutAdopt(changelog: string): string[] {
  return changelog
    .split(/^(?=## )/m)
    .filter((part) => part.startsWith('## ') && !/^Adopt:/m.test(part))
    .map((entry) => entry.split('\n', 1)[0]);
}
