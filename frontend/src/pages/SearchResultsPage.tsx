import { useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';
import { CatalogPosterCard } from '../components/CatalogPosterCard';
import { useCatalogSearch } from '../catalog/queryHooks';
import type { MediaSearchResult, SearchResult } from '../types';
import { Seo } from '../seo/Seo';
import { NOINDEX_ROBOTS } from '../seo/robots';

const MAX_PAGES = 500;

export function SearchResultsPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const query = (searchParams.get('q') ?? '').trim();
  const page = parsePage(searchParams.get('page'));

  const searchQuery = useCatalogSearch(query, page, { keepPreviousData: true });
  const results = useMemo(
    () => (searchQuery.data?.content ?? []).filter(isMediaSearchResult),
    [searchQuery.data],
  );

  const totalPages = Math.min(searchQuery.data?.totalPages ?? 1, MAX_PAGES);
  const hasQuery = query.length >= 2;

  const goToPage = (next: number) => {
    setSearchParams({ q: query, page: String(next) });
    window.scrollTo(0, 0);
  };

  return (
    <main className="container page-shell" aria-busy={searchQuery.isFetching}>
      <Seo
        title={query ? `Search: ${query} | QuackTrack` : 'Search | QuackTrack'}
        description={query ? `Search results for “${query}” on QuackTrack.` : 'Search movies and TV shows on QuackTrack.'}
        canonicalPath="/search"
        robots={NOINDEX_ROBOTS}
        type="website"
      />

      <div style={{ marginBottom: 28 }}>
        <h1 style={{ margin: 0, fontSize: 30, lineHeight: 1.1, letterSpacing: '-0.03em' }}>
          {query ? <>Results for “{query}”</> : 'Search'}
        </h1>
        {hasQuery && !searchQuery.isLoading && !searchQuery.isError && (
          <p style={{ margin: '10px 0 0', color: 'var(--text-dim)', fontSize: 13 }}>
            {searchQuery.data?.totalElements ?? results.length} result
            {(searchQuery.data?.totalElements ?? results.length) === 1 ? '' : 's'} found
          </p>
        )}
      </div>

      {!hasQuery ? (
        <SearchState label="Type at least two characters to search shows and movies." />
      ) : searchQuery.isLoading ? (
        <SearchState label="Searching TMDB…" />
      ) : searchQuery.isError ? (
        <SearchState label="Search failed. Please try again." />
      ) : results.length === 0 ? (
        <SearchState label={`No titles found for “${query}”.`} />
      ) : (
        <>
          <div className="catalog-grid">
            {results.map((result, index) => (
              <div key={`${result.mediaType}-${result.id}`} style={{ minWidth: 0 }}>
                <CatalogPosterCard media={result} priority={index < 5} />
              </div>
            ))}
          </div>

          {totalPages > 1 && (
            <nav
              aria-label="Search results pages"
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                gap: 16,
                marginTop: 40,
              }}
            >
              <button
                type="button"
                className="btn"
                disabled={page <= 1 || searchQuery.isFetching}
                onClick={() => goToPage(page - 1)}
              >
                Previous
              </button>
              <span style={{ fontSize: 13, color: 'var(--text-dim)' }}>
                Page {page} of {totalPages}
              </span>
              <button
                type="button"
                className="btn"
                disabled={page >= totalPages || searchQuery.isFetching}
                onClick={() => goToPage(page + 1)}
              >
                Next
              </button>
            </nav>
          )}
        </>
      )}
    </main>
  );
}

function SearchState({ label }: { label: string }) {
  return (
    <div className="card" data-nosnippet="" style={{ padding: 20, color: 'var(--text-dim)' }}>
      {label}
    </div>
  );
}

function parsePage(value: string | null) {
  const parsed = Number.parseInt(value ?? '', 10);
  if (!Number.isFinite(parsed) || parsed < 1) {
    return 1;
  }
  return Math.min(parsed, MAX_PAGES);
}

function isMediaSearchResult(result: SearchResult): result is MediaSearchResult {
  return result.resultType === 'media';
}
