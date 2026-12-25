import { describe, expect, test } from 'vitest';
import { parseCsv } from './csv';
import { ImportFileError, parseImportFiles } from './parsers';

const csvFile = (name: string, text: string) => ({ name, text });

describe('parseCsv', () => {
  test('handles quoted commas, escaped quotes, and CRLF', () => {
    const rows = parseCsv('Name,Year\r\n"Love, Actually",2003\r\n"The ""Best"" Film",2010\r\n');

    expect(rows).toEqual([
      { name: 'Love, Actually', year: '2003' },
      { name: 'The "Best" Film', year: '2010' },
    ]);
  });

  test('strips the byte order mark and lowercases headers', () => {
    expect(parseCsv('﻿Const,YOUR RATING\ntt1,8\n')).toEqual([{ const: 'tt1', 'your rating': '8' }]);
  });

  test('keeps line breaks inside quoted fields and skips blank rows', () => {
    expect(parseCsv('Name,Note\n"A","line one\nline two"\n\n')).toEqual([{ name: 'A', note: 'line one\nline two' }]);
  });

  test('returns nothing for an empty file', () => {
    expect(parseCsv('')).toEqual([]);
  });
});

describe('Letterboxd', () => {
  const header = 'Date,Name,Year,Letterboxd URI';

  test('merges watched, ratings, and diary into one film', () => {
    const { source, items } = parseImportFiles([
      csvFile('watched.csv', `${header}\n2021-01-01,Fight Club,1999,https://boxd.it/a\n`),
      csvFile('ratings.csv', `${header},Rating\n2021-02-02,Fight Club,1999,https://boxd.it/a,4.5\n`),
      csvFile('diary.csv', `${header},Rating,Rewatch,Tags,Watched Date\n2021-03-03,Fight Club,1999,https://boxd.it/x,4.5,,,2021-03-01\n`),
    ]);

    expect(source).toBe('letterboxd');
    expect(items).toEqual([
      { mediaType: 'movie', title: 'Fight Club', year: 1999, status: 'completed', score: 9, watchedAt: '2021-03-01' },
    ]);
  });

  test('keeps the latest watch date across rewatches', () => {
    const { items } = parseImportFiles([
      csvFile(
        'diary.csv',
        `${header},Rating,Rewatch,Tags,Watched Date\n2020-01-01,Heat,1995,u,,,,2020-01-01\n2022-01-01,Heat,1995,u,,Yes,,2022-01-01\n2021-01-01,Heat,1995,u,,Yes,,2021-01-01\n`,
      ),
    ]);

    expect(items).toHaveLength(1);
    expect(items[0].watchedAt).toBe('2022-01-01');
  });

  test('treats the watchlist as planned, unless the film was also watched', () => {
    const { items } = parseImportFiles([
      csvFile('watchlist.csv', `${header}\n2021-01-01,Dune,2021,u\n2021-01-01,Heat,1995,u\n`),
      csvFile('watched.csv', `${header}\n2021-02-01,Heat,1995,u\n`),
    ]);

    expect(items.find((item) => item.title === 'Dune')?.status).toBe('planning');
    expect(items.find((item) => item.title === 'Heat')?.status).toBe('completed');
  });

  test('keeps same-titled films from different years apart', () => {
    const { items } = parseImportFiles([csvFile('watched.csv', `${header}\n2021-01-01,Dune,1984,u\n2021-01-01,Dune,2021,u\n`)]);

    expect(items.map((item) => item.year)).toEqual([1984, 2021]);
  });

  test('explains when an export has none of the expected files', () => {
    expect(() => parseImportFiles([csvFile('reviews.csv', `${header},Rating,Review\n2021-01-01,Heat,1995,u,4,Great\n`)])).toThrow(
      /watched\.csv/,
    );
  });
});

describe('IMDb', () => {
  const header = 'Const,Your Rating,Date Rated,Title,URL,Title Type,IMDb Rating,Runtime (mins),Year,Genres,Num Votes,Release Date,Directors';

  test('reads ratings', () => {
    const { source, items } = parseImportFiles([
      csvFile('ratings.csv', `${header}\ntt0137523,9,2021-03-04,Fight Club,u,Movie,8.8,139,1999,Drama,1,1999-10-15,David Fincher\n`),
    ]);

    expect(source).toBe('imdb');
    expect(items).toEqual([
      { imdbId: 'tt0137523', mediaType: undefined, title: 'Fight Club', year: 1999, status: 'completed', score: 9, watchedAt: '2021-03-04' },
    ]);
  });

  test('recognizes headers in a different case or with Date Added', () => {
    const { items } = parseImportFiles([csvFile('ratings.csv', 'const,your rating,date added,title\ntt1,7,2020-01-02,Heat\n')]);

    expect(items[0]).toMatchObject({ imdbId: 'tt1', score: 7, watchedAt: '2020-01-02' });
  });

  test('treats unrated rows as a watchlist', () => {
    const { items } = parseImportFiles([csvFile('watchlist.csv', 'Position,Const,Created,Title,Title Type,Year\n1,tt2,2021-01-01,Dune,Movie,2021\n')]);

    expect(items[0]).toMatchObject({ imdbId: 'tt2', status: 'planning' });
    expect(items[0].watchedAt).toBeUndefined();
  });

  test('keeps the rating whichever file comes first', () => {
    const watchlist = csvFile('watchlist.csv', 'Position,Const,Created,Title\n1,tt1,2019-01-01,Heat\n');
    const ratings = csvFile('ratings.csv', 'Const,Your Rating,Date Rated,Title\ntt1,7,2020-01-02,Heat\n');

    for (const files of [[watchlist, ratings], [ratings, watchlist]]) {
      const { items } = parseImportFiles(files);
      expect(items).toHaveLength(1);
      expect(items[0]).toMatchObject({ imdbId: 'tt1', status: 'completed', score: 7, watchedAt: '2020-01-02' });
    }
  });

  test('marks series and skips episodes', () => {
    const { items, skipped } = parseImportFiles([
      csvFile(
        'ratings.csv',
        `Const,Your Rating,Title,Title Type\ntt1,8,Breaking Bad,TV Series\ntt2,8,Ozymandias,TV Episode\ntt3,8,Chernobyl,TV Mini Series\n`,
      ),
    ]);

    expect(items.map((item) => [item.imdbId, item.mediaType])).toEqual([
      ['tt1', 'tv'],
      ['tt3', 'tv'],
    ]);
    expect(skipped).toBe(1);
  });

  test('ignores dates in an unknown format instead of guessing', () => {
    const { items } = parseImportFiles([csvFile('ratings.csv', 'Const,Your Rating,Date Rated\ntt1,8,03/04/2021\n')]);

    expect(items[0].watchedAt).toBeUndefined();
  });
});

describe('Trakt', () => {
  const movie = { title: 'Fight Club', year: 1999, ids: { tmdb: 550, imdb: 'tt0137523' } };
  const show = { title: 'Breaking Bad', year: 2008, ids: { tmdb: 1396, imdb: 'tt0903747' } };

  test('reads watched movies', () => {
    const { source, items } = parseImportFiles([
      csvFile('watched-movies.json', JSON.stringify([{ plays: 2, last_watched_at: '2021-03-04T20:00:00.000Z', movie }])),
    ]);

    expect(source).toBe('trakt');
    expect(items).toEqual([
      { mediaType: 'movie', tmdbId: 550, imdbId: 'tt0137523', title: 'Fight Club', year: 1999, status: 'completed', watchedAt: '2021-03-04T20:00:00.000Z' },
    ]);
  });

  test('reads watched shows with their episodes', () => {
    const { items } = parseImportFiles([
      csvFile(
        'watched-shows.json',
        JSON.stringify([
          { plays: 3, show, seasons: [{ number: 1, episodes: [{ number: 1, plays: 1 }, { number: 2, plays: 2 }] }, { number: 2, episodes: [{ number: 1 }] }] },
        ]),
      ),
    ]);

    expect(items[0]).toMatchObject({ mediaType: 'tv', tmdbId: 1396, status: 'watching' });
    expect(items[0].episodes).toEqual([
      { season: 1, episode: 1 },
      { season: 1, episode: 2 },
      { season: 2, episode: 1 },
    ]);
  });

  test('merges ratings and history, and skips episode and season ratings', () => {
    const { items, skipped } = parseImportFiles([
      csvFile(
        'ratings.json',
        JSON.stringify([
          { type: 'movie', rating: 9, rated_at: '2021-01-01T00:00:00.000Z', movie },
          { type: 'season', rating: 7, rated_at: '2021-01-01T00:00:00.000Z', show },
          { type: 'episode', rating: 10, rated_at: '2021-01-01T00:00:00.000Z', show, episode: { season: 1, number: 1 } },
        ]),
      ),
      csvFile('watched.json', JSON.stringify([{ last_watched_at: '2022-01-01T00:00:00.000Z', movie }])),
    ]);

    expect(items).toHaveLength(1);
    expect(items[0]).toMatchObject({ tmdbId: 550, score: 9, status: 'completed', watchedAt: '2022-01-01T00:00:00.000Z' });
    expect(skipped).toBe(2);
  });

  test('imports collected titles as planned, without marking episodes watched', () => {
    const { items } = parseImportFiles([
      csvFile('collection-movies.json', JSON.stringify([{ collected_at: '2021-01-01T00:00:00.000Z', movie }])),
      csvFile(
        'collection-shows.json',
        JSON.stringify([
          { last_collected_at: '2021-01-01T00:00:00.000Z', show, seasons: [{ number: 1, episodes: [{ number: 1 }] }] },
        ]),
      ),
    ]);

    expect(items).toMatchObject([
      { tmdbId: 550, status: 'planning' },
      { tmdbId: 1396, status: 'planning' },
    ]);
    expect(items[1].episodes).toBeUndefined();
  });

  test('keeps the watchlist as planned, unless the title was also watched', () => {
    const { items } = parseImportFiles([
      csvFile(
        'watchlist.json',
        JSON.stringify([
          { listed_at: '2021-01-01T00:00:00.000Z', type: 'show', show },
          { listed_at: '2021-01-01T00:00:00.000Z', type: 'movie', movie },
        ]),
      ),
      csvFile('watched.json', JSON.stringify([{ last_watched_at: '2022-01-01T00:00:00.000Z', movie }])),
    ]);

    expect(items.find((item) => item.tmdbId === 1396)?.status).toBe('planning');
    expect(items.find((item) => item.tmdbId === 550)?.status).toBe('completed');
  });

  test('finds lists nested in a full backup', () => {
    const { items } = parseImportFiles([
      csvFile('backup.json', JSON.stringify({ username: 'duck', stats: { plays: 3 }, watched: { movies: [{ last_watched_at: '2021-01-01T00:00:00.000Z', movie }] } })),
    ]);

    expect(items.map((item) => item.tmdbId)).toEqual([550]);
  });

  test('builds episodes from watch history', () => {
    const { items } = parseImportFiles([
      csvFile(
        'history.json',
        JSON.stringify([
          { watched_at: '2021-01-01T00:00:00.000Z', type: 'episode', show, episode: { season: 1, number: 1 } },
          { watched_at: '2021-01-02T00:00:00.000Z', type: 'episode', show, episode: { season: 1, number: 2 } },
        ]),
      ),
    ]);

    expect(items).toHaveLength(1);
    expect(items[0].episodes).toEqual([
      { season: 1, episode: 1 },
      { season: 1, episode: 2 },
    ]);
  });

  test('rejects invalid JSON with the file name', () => {
    expect(() => parseImportFiles([csvFile('broken.json', '{nope')])).toThrow('broken.json');
  });
});

describe('unsupported files', () => {
  test.each([
    ['an unknown CSV', csvFile('other.csv', 'a,b\n1,2\n')],
    ['an empty CSV', csvFile('empty.csv', '')],
    ['unrelated JSON', csvFile('other.json', '{"hello":"world"}')],
    ['another file type', csvFile('notes.txt', 'hello')],
  ])('rejects %s', (_label, file) => {
    expect(() => parseImportFiles([file])).toThrow(ImportFileError);
  });
});
