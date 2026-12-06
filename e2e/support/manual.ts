import { readdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { repoRoot } from './paths.ts';

/** readManual returns the text of each page of the manual, by file name. */
export async function readManual(): Promise<Record<string, string>> {
  const dir = join(repoRoot, 'docs');
  const pages: Record<string, string> = {};
  for (const name of (await readdir(dir)).filter((file) => file.endsWith('.md'))) {
    pages[name] = await readFile(join(dir, name), 'utf8');
  }
  return pages;
}

/** commandsOf returns the commands that a page shows in its code blocks: the lines that start with "$ ". */
export function commandsOf(page: string): string[] {
  return page.split('\n').filter((line) => line.startsWith('$ ')).map((line) => line.slice(2));
}
