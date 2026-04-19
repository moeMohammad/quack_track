import { useState } from 'react';
import { CatalogPosterCard } from '../components/CatalogPosterCard';
import { useDiscoveredCatalog, useTrendingCatalog } from '../catalog/queryHooks';
import type { MediaSummary } from '../types';

export function BrowsePage() {
  const trendingQuery = useTrendingCatalog('movie');
  const topRatedQuery = useDiscoveredCatalog('movie', 'vote_average.desc');
  const recentlyAddedQuery = useDiscoveredCatalog('movie', 'primary_release_date.desc');
  const seasonalQuery = useDiscoveredCatalog('tv', 'popularity.desc');
  const [searchValue, setSearchValue] = useState('');
  const [genreValue, setGenreValue] = useState('all');
  const [yearValue, setYearValue] = useState('all');
  const [formatValue, setFormatValue] = useState<'all' | 'movie' | 'tv'>('all');

  const trending = trendingQuery.data?.content ?? [];
  const topRated = uniqueMedia(topRatedQuery.data?.content ?? [], trending);
  const recentlyAdded = uniqueMedia(recentlyAddedQuery.data?.content ?? [], [...trending, ...topRated]);
  const seasonal = uniqueMedia(
    (seasonalQuery.data?.content ?? []).filter((item) => item.mediaType === 'tv'),
    [...trending, ...topRated, ...recentlyAdded],
  );
  const allSections = [...trending, ...topRated, ...recentlyAdded, ...seasonal];
  const genreOptions = uniqueGenres(allSections);
  const yearOptions = uniqueYears(allSections);
  const hasActiveFilters =
    searchValue.trim().length > 0 || genreValue !== 'all' || yearValue !== 'all' || formatValue !== 'all';

  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80 }}>
      <BrowseToolbar
        searchValue={searchValue}
        genreValue={genreValue}
        yearValue={yearValue}
        formatValue={formatValue}
        genreOptions={genreOptions}
        yearOptions={yearOptions}
        onSearchChange={setSearchValue}
        onGenreChange={setGenreValue}
        onYearChange={setYearValue}
        onFormatChange={(value) => setFormatValue(value as 'all' | 'movie' | 'tv')}
        onReset={() => {
          setSearchValue('');
          setGenreValue('all');
          setYearValue('all');
          setFormatValue('all');
        }}
        showReset={hasActiveFilters}
      />

      <CatalogSection
        title="Trending now"
        moreLabel="Live from TMDB"
        items={filterBrowseItems(trending, { searchValue, genreValue, yearValue, formatValue })}
        isLoading={trendingQuery.isLoading}
        isError={trendingQuery.isError}
        emptyLabel="No trending titles match the current filters."
        ranked
      />

      <CatalogSection
        title="Top rated"
        moreLabel="Fan favorites"
        items={filterBrowseItems(topRated, { searchValue, genreValue, yearValue, formatValue })}
        isLoading={topRatedQuery.isLoading}
        isError={topRatedQuery.isError}
        emptyLabel="No top-rated titles match the current filters."
      />

      <CatalogSection
        title="Recently added"
        moreLabel="Latest releases"
        items={filterBrowseItems(recentlyAdded, { searchValue, genreValue, yearValue, formatValue })}
        isLoading={recentlyAddedQuery.isLoading}
        isError={recentlyAddedQuery.isError}
        emptyLabel="No recent releases match the current filters."
      />

      <CatalogSection
        title="Popular this season"
        moreLabel="TV spotlight"
        items={filterBrowseItems(seasonal, { searchValue, genreValue, yearValue, formatValue })}
        isLoading={seasonalQuery.isLoading}
        isError={seasonalQuery.isError}
        emptyLabel="No seasonal titles match the current filters."
      />
    </div>
  );
}

function BrowseToolbar({
  searchValue,
  genreValue,
  yearValue,
  formatValue,
  genreOptions,
  yearOptions,
  onSearchChange,
  onGenreChange,
  onYearChange,
  onFormatChange,
  onReset,
  showReset,
}: {
  searchValue: string;
  genreValue: string;
  yearValue: string;
  formatValue: 'all' | 'movie' | 'tv';
  genreOptions: string[];
  yearOptions: number[];
  onSearchChange: (value: string) => void;
  onGenreChange: (value: string) => void;
  onYearChange: (value: string) => void;
  onFormatChange: (value: string) => void;
  onReset: () => void;
  showReset: boolean;
}) {
  return (
    <section style={{ marginBottom: 42 }}>
      <div style={{ marginBottom: 14 }}>
        <div className="pill pill-accent" style={{ marginBottom: 12 }}>
          Browse the live TMDB catalog
        </div>
        <h1 style={{ margin: 0, fontSize: 34, lineHeight: 1.08, letterSpacing: '-0.03em' }}>Discover movies and TV in a poster-first layout.</h1>
        <p style={{ margin: '10px 0 0', color: 'var(--text-dim)', maxWidth: 760, lineHeight: 1.6 }}>
          The oversized cards were coming from grid sizing, so this view now keeps the artwork uniform, lets you filter what is on screen,
          and falls back to other TMDB art before showing a placeholder.
        </p>
      </div>

      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 18, alignItems: 'flex-end' }}>
        <FilterField label="Search" style={{ flex: '1 1 220px' }}>
          <div style={{ position: 'relative' }}>
            <span
              aria-hidden
              style={{
                position: 'absolute',
                left: 14,
                top: '50%',
                transform: 'translateY(-50%)',
                color: 'var(--text-mute)',
                fontSize: 13,
              }}
            >
              /
            </span>
            <input
              value={searchValue}
              onChange={(event) => onSearchChange(event.target.value)}
              placeholder="Search titles"
              style={{
                width: '100%',
                borderRadius: 'var(--radius)',
                border: '1px solid var(--border-soft)',
                background: 'var(--bg-elev)',
                color: 'var(--text)',
                padding: '13px 14px 13px 34px',
                fontSize: 14,
                outline: 'none',
                boxShadow: 'var(--shadow)',
              }}
            />
          </div>
        </FilterField>

        <FilterField label="Genres" style={{ flex: '1 1 180px' }}>
          <select value={genreValue} onChange={(event) => onGenreChange(event.target.value)} style={selectStyle}>
            <option value="all">Any</option>
            {genreOptions.map((genre) => (
              <option key={genre} value={genre}>
                {genre}
              </option>
            ))}
          </select>
        </FilterField>

        <FilterField label="Year" style={{ flex: '1 1 160px' }}>
          <select value={yearValue} onChange={(event) => onYearChange(event.target.value)} style={selectStyle}>
            <option value="all">Any</option>
            {yearOptions.map((year) => (
              <option key={year} value={String(year)}>
                {year}
              </option>
            ))}
          </select>
        </FilterField>

        <FilterField label="Format" style={{ flex: '1 1 160px' }}>
          <select value={formatValue} onChange={(event) => onFormatChange(event.target.value)} style={selectStyle}>
            <option value="all">Any</option>
            <option value="movie">Movie</option>
            <option value="tv">TV</option>
          </select>
        </FilterField>

        {showReset ? (
          <button className="btn" type="button" onClick={onReset} style={{ height: 46 }}>
            Reset
          </button>
        ) : null}
      </div>
    </section>
  );
}

function FilterField({
  label,
  style,
  children,
}: {
  label: string;
  style?: React.CSSProperties;
  children: React.ReactNode;
}) {
  return (
    <label style={{ display: 'flex', flexDirection: 'column', gap: 8, minWidth: 0, ...style }}>
      <span style={{ fontSize: 12, fontWeight: 600, letterSpacing: '0.08em', textTransform: 'uppercase', color: 'var(--text-dim)' }}>
        {label}
      </span>
      {children}
    </label>
  );
}

function CatalogSection({
  title,
  moreLabel,
  items,
  isLoading,
  isError,
  emptyLabel,
  ranked = false,
}: {
  title: string;
  moreLabel: string;
  items: MediaSummary[];
  isLoading: boolean;
  isError: boolean;
  emptyLabel: string;
  ranked?: boolean;
}) {
  return (
    <section style={{ marginBottom: 52 }}>
      <div className="section-head" style={{ marginBottom: 18 }}>
        <h2>{title}</h2>
        <span className="more">{moreLabel}</span>
      </div>
      <CatalogGrid items={items} isLoading={isLoading} isError={isError} emptyLabel={emptyLabel} ranked={ranked} />
    </section>
  );
}

function CatalogGrid({
  items,
  isLoading,
  isError,
  emptyLabel,
  ranked = false,
}: {
  items: MediaSummary[];
  isLoading: boolean;
  isError: boolean;
  emptyLabel: string;
  ranked?: boolean;
}) {
  if (isLoading) {
    return <CatalogState label="Loading live catalog cards…" />;
  }

  if (isError) {
    return <CatalogState label="That TMDB section failed to load." />;
  }

  if (items.length === 0) {
    return <CatalogState label={emptyLabel} />;
  }

  return (
    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(5, minmax(0, 1fr))', gap: 22, alignItems: 'start' }}>
      {items.map((item, index) => (
        <CatalogPosterCard key={`${item.mediaType}-${item.id}`} media={item} rank={ranked ? index + 1 : undefined} />
      ))}
    </div>
  );
}

function CatalogState({ label }: { label: string }) {
  return (
    <div className="card" style={{ padding: 20, color: 'var(--text-dim)' }}>
      {label}
    </div>
  );
}

function uniqueMedia(items: MediaSummary[], seenItems: MediaSummary[]) {
  const seen = new Set(seenItems.map((item) => `${item.mediaType}-${item.id}`));
  return items.filter((item) => !seen.has(`${item.mediaType}-${item.id}`));
}

function uniqueGenres(items: MediaSummary[]) {
  return [...new Set(items.flatMap((item) => item.genreNames ?? []))].sort((left, right) => left.localeCompare(right));
}

function uniqueYears(items: MediaSummary[]) {
  return [...new Set(items.map((item) => item.releaseYear).filter((value): value is number => typeof value === 'number'))].sort(
    (left, right) => right - left,
  );
}

function filterBrowseItems(
  items: MediaSummary[],
  filters: {
    searchValue: string;
    genreValue: string;
    yearValue: string;
    formatValue: 'all' | 'movie' | 'tv';
  },
) {
  const search = filters.searchValue.trim().toLowerCase();

  return items.filter((item) => {
    if (filters.formatValue !== 'all' && item.mediaType !== filters.formatValue) {
      return false;
    }

    if (filters.genreValue !== 'all' && !(item.genreNames ?? []).includes(filters.genreValue)) {
      return false;
    }

    if (filters.yearValue !== 'all' && String(item.releaseYear ?? '') !== filters.yearValue) {
      return false;
    }

    if (search.length > 0 && !item.title.toLowerCase().includes(search)) {
      return false;
    }

    return true;
  });
}

const selectStyle: React.CSSProperties = {
  width: '100%',
  borderRadius: 'var(--radius)',
  border: '1px solid var(--border-soft)',
  background: 'var(--bg-elev)',
  color: 'var(--text)',
  padding: '13px 14px',
  fontSize: 14,
  outline: 'none',
  boxShadow: 'var(--shadow)',
};
