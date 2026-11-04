import type { ImportFile } from './parsers';

// Archives also hold deleted films, liked films, and custom lists, none of which
// mean the person watched something.
const IGNORED_ARCHIVE_FOLDERS = ['deleted/', 'orphaned/', 'likes/', 'lists/'];

export async function readImportFiles(files: File[]): Promise<ImportFile[]> {
  const nested = await Promise.all(
    files.map((file) => (file.name.toLowerCase().endsWith('.zip') ? readZip(file) : readTextFile(file))),
  );
  return nested.flat();
}

async function readTextFile(file: File): Promise<ImportFile[]> {
  return [{ name: file.name, text: await file.text() }];
}

async function readZip(file: File): Promise<ImportFile[]> {
  const { strFromU8, unzipSync } = await import('fflate');
  const archive = unzipSync(new Uint8Array(await file.arrayBuffer()), {
    filter: ({ name }) => isUsableArchiveEntry(name),
  });
  return Object.entries(archive).map(([name, contents]) => ({ name, text: strFromU8(contents) }));
}

function isUsableArchiveEntry(name: string): boolean {
  const path = name.toLowerCase();
  const isData = path.endsWith('.csv') || path.endsWith('.json');
  return isData && !IGNORED_ARCHIVE_FOLDERS.some((folder) => path.includes(folder));
}
