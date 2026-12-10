import { readFile } from 'node:fs/promises';

// What a development build on a fixture project read: the events that it
// decoded, the reads of a whole log and the asks for raw events.
export interface ReadTrace {
  read: number;
  decodes: number;
  asks: number;
}

// lastReadTrace returns the counts of the last line of the trace file, or of
// the last line of command, when the lines start with the name of a command.
export async function lastReadTrace(file: string, command?: string): Promise<ReadTrace> {
  const lines = (await readFile(file, 'utf8')).trim().split('\n');
  const line = lines.findLast((l) => command === undefined || l.startsWith(`${command} `))!;
  const [read, decodes, asks] = ['read', 'decodes', 'asks'].map((key) => Number(line.match(new RegExp(`${key}=(\\d+)`))![1]));
  return { read, decodes, asks };
}
