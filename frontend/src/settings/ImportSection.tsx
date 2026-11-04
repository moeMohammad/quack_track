import { useEffect, useRef, useState, type ChangeEvent } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { runImport, type ImportProgress } from '../imports/api';
import { ImportFileError, parseImportFiles, type ImportSource, type ParsedImport } from '../imports/parsers';
import { readImportFiles } from '../imports/readFiles';
import { errorStyle, headingStyle, noteStyle, rowStyle, sectionStyle, textStyle } from './styles';

const SOURCE_NAMES: Record<ImportSource, string> = {
  letterboxd: 'Letterboxd',
  imdb: 'IMDb',
  trakt: 'Trakt',
};

export function ImportSection() {
  const queryClient = useQueryClient();
  const [parsed, setParsed] = useState<ParsedImport | null>(null);
  const [progress, setProgress] = useState<ImportProgress | null>(null);
  const [running, setRunning] = useState(false);
  const [finished, setFinished] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const controller = useRef<AbortController | null>(null);

  useEffect(() => () => controller.current?.abort(), []);

  const reset = () => {
    setParsed(null);
    setProgress(null);
    setFinished(false);
    setError(null);
  };

  const handleFiles = async (event: ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(event.target.files ?? []);
    event.target.value = '';
    if (files.length === 0) return;
    reset();
    try {
      setParsed(parseImportFiles(await readImportFiles(files)));
    } catch (caught) {
      setError(caught instanceof ImportFileError ? caught.message : "We couldn't read this file.");
    }
  };

  const start = async () => {
    if (!parsed) return;
    const run = new AbortController();
    controller.current = run;
    setRunning(true);
    setError(null);
    try {
      await runImport(parsed.items, setProgress, run.signal);
      setFinished(true);
    } catch (caught) {
      if (!run.signal.aborted) {
        const detail = caught instanceof Error ? caught.message : 'Something went wrong.';
        setError(`The import stopped: ${detail} Titles added so far are saved, so you can run the same file again to continue.`);
      }
    } finally {
      setRunning(false);
      void queryClient.invalidateQueries({ queryKey: ['user-library'] });
      void queryClient.invalidateQueries({ queryKey: ['user-profile'] });
      void queryClient.invalidateQueries({ queryKey: ['airing-soon'] });
    }
  };

  return (
    <section className="card" style={sectionStyle} aria-labelledby="import-heading">
      <div>
        <h2 id="import-heading" style={headingStyle}>Import your history</h2>
        <p style={textStyle}>
          Bring your watch history, ratings, and watchlist from Letterboxd, IMDb, or Trakt. Titles already in your
          library stay exactly as they are, and imports don't post to your followers' feeds.
        </p>
      </div>

      <details>
        <summary style={{ cursor: 'pointer', fontSize: 13 }}>Which file do I need?</summary>
        <ul style={{ ...textStyle, paddingLeft: 18 }}>
          <li><strong>Letterboxd:</strong> the ZIP from Settings, then Data, then Export your data.</li>
          <li><strong>IMDb:</strong> the CSV exported from your Ratings or Watchlist page.</li>
          <li><strong>Trakt:</strong> JSON of your watched titles, ratings, or watchlist.</li>
        </ul>
      </details>

      {!running && (
        <div style={rowStyle}>
          <label className="btn btn-ghost" style={{ cursor: 'pointer' }}>
            Choose files
            <input
              type="file"
              accept=".zip,.csv,.json"
              multiple
              onChange={handleFiles}
              aria-label="Choose export files"
              style={{ position: 'absolute', width: 1, height: 1, opacity: 0 }}
            />
          </label>
          <span style={noteStyle}>Your files are read in this browser and are not uploaded.</span>
        </div>
      )}

      {error && <div role="alert" style={errorStyle}>{error}</div>}

      {parsed && !running && !finished && (
        <div style={rowStyle}>
          <span style={{ fontSize: 13 }}>
            Found {parsed.items.length.toLocaleString()} {parsed.items.length === 1 ? 'title' : 'titles'} from{' '}
            {SOURCE_NAMES[parsed.source]}.
            {parsed.skipped > 0 && ` ${parsed.skipped.toLocaleString()} rows can't be imported, such as single episodes.`}
          </span>
          <button type="button" className="btn btn-primary" onClick={start} disabled={parsed.items.length === 0}>
            Start import
          </button>
        </div>
      )}

      {running && progress && (
        <div style={{ display: 'grid', gap: 8 }}>
          <label style={{ display: 'grid', gap: 6, fontSize: 13 }}>
            Importing {progress.done.toLocaleString()} of {progress.total.toLocaleString()}
            <progress value={progress.done} max={progress.total || 1} style={{ width: '100%' }} />
          </label>
          <div style={rowStyle}>
            <button type="button" className="btn btn-ghost" onClick={() => controller.current?.abort()}>Stop</button>
            <span style={noteStyle}>Keep this page open until it finishes.</span>
          </div>
        </div>
      )}

      {!running && progress && <ImportSummary progress={progress} finished={finished} />}
    </section>
  );
}

function ImportSummary({ progress, finished }: { progress: ImportProgress; finished: boolean }) {
  const { imported, exists, unmatched, failed } = progress.counts;
  return (
    <div role="status" style={{ display: 'grid', gap: 8, fontSize: 13 }}>
      <strong>{finished ? 'Import finished' : 'Import stopped'}</strong>
      <span>
        {imported.toLocaleString()} added, {exists.toLocaleString()} already in your library,{' '}
        {unmatched.toLocaleString()} not found{failed > 0 ? `, ${failed.toLocaleString()} failed` : ''}.
      </span>
      {failed > 0 && <span style={noteStyle}>Run the same file again to retry the titles that failed.</span>}
      {progress.unmatched.length > 0 && (
        <details>
          <summary style={{ cursor: 'pointer' }}>Show titles we couldn't find</summary>
          <p style={noteStyle}>
            We only add a title when we're sure it's the right one, so you can add these yourself from search.
          </p>
          <ul style={{ ...textStyle, paddingLeft: 18, maxHeight: 220, overflowY: 'auto' }}>
            {progress.unmatched.map((title, index) => <li key={`${title}-${index}`}>{title}</li>)}
          </ul>
        </details>
      )}
    </div>
  );
}
