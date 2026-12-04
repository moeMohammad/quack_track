import { useCallback, useDeferredValue, useEffect, useMemo, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { CatalogPosterCard } from '../components/CatalogPosterCard';
import { useDebouncedValue } from '../components/useDebouncedValue';
import { useCatalogSearch, useDiscoveredCatalog, useTrendingCatalog } from '../catalog/queryHooks';
import type { MediaSearchResult, MediaSummary, SearchResult } from '../types';
import { useBrowseRecommendations } from '../recommendations/queryHooks';
import {
  recordRecommendationEvent,
  recordRecommendationEventsBatch,
  type RecommendationEventRequest,
} from '../recommendations/api';
import { JsonLd } from '../seo/JsonLdScript';
import { buildBreadcrumbJsonLd, buildOrganizationJsonLd, buildWebsiteJsonLd } from '../seo/jsonLd';
import { Seo } from '../seo/Seo';
import { absoluteSeoUrl } from '../seo/utils';
import { useLocation, useSearchParams } from 'react-router-dom';

type RecommendationSectionKey = 'personal' | 'followed_watched';
type BrowseMediaItem = MediaSummary & {
  reason?: string;
  reasonCode?: string | null;
  sourceTypes?: string[];
  exploration?: boolean;
};
const EMPTY_BROWSE_ITEMS: BrowseMediaItem[] = [];
const EMPTY_MEDIA_ITEMS: MediaSummary[] = [];

export function BrowsePage() {
  const location = useLocation();
  const [searchParams] = useSearchParams();
  const canonicalPath = location.pathname === '/' ? '/' : '/browse';
  const queryClient = useQueryClient();
  const recommendationsQuery = useBrowseRecommendations();
  const trendingQuery = useTrendingCatalog('movie');
  const topRatedQuery = useDiscoveredCatalog('movie', 'vote_average.desc');
  const recentlyAddedQuery = useDiscoveredCatalog('movie', 'primary_release_date.desc');
  const seasonalQuery = useDiscoveredCatalog('tv', 'popularity.desc');
  const initialFormat = searchParams.get('format');
  const initialGenre = searchParams.get('genre');
  const [searchValue, setSearchValue] = useState('');
  const [genreValue, setGenreValue] = useState(initialGenre && initialGenre.trim() ? initialGenre.trim() : 'all');
  const [yearValue, setYearValue] = useState('all');
  const [formatValue, setFormatValue] = useState<'all' | 'movie' | 'tv'>(
    initialFormat === 'movie' || initialFormat === 'tv' ? initialFormat : 'all',
  );
  const deferredSearchValue = useDeferredValue(searchValue);
  const deferredGenreValue = useDeferredValue(genreValue);
  const deferredYearValue = useDeferredValue(yearValue);
  const deferredFormatValue = useDeferredValue(formatValue);
  const trimmedSearchText = searchValue.trim();
  const debouncedSearchText = useDebouncedValue(trimmedSearchText, 220);
  const liveSearchActive = trimmedSearchText.length >= 2;
  const searchQuery = useCatalogSearch(debouncedSearchText);
  const filtersPending =
    searchValue !== deferredSearchValue ||
    trimmedSearchText !== debouncedSearchText ||
    genreValue !== deferredGenreValue ||
    yearValue !== deferredYearValue ||
    formatValue !== deferredFormatValue;
  const deferredFilters = useMemo(
    () => ({
      genreValue: deferredGenreValue,
      yearValue: deferredYearValue,
      formatValue: deferredFormatValue,
    }),
    [deferredFormatValue, deferredGenreValue, deferredYearValue],
  );

  const [hiddenRecommendations, setHiddenRecommendations] = useState<Set<string>>(new Set());
  const recommendationRequestIdRef = useRef(randomRequestId());
  const lastRecommendationGeneratedAtRef = useRef<string | null | undefined>(undefined);
  const loggedImpressionsRef = useRef<Set<string>>(new Set());
  useEffect(() => {
    if (lastRecommendationGeneratedAtRef.current !== recommendationsQuery.data?.generatedAt) {
      recommendationRequestIdRef.current = randomRequestId();
      loggedImpressionsRef.current = new Set();
      lastRecommendationGeneratedAtRef.current = recommendationsQuery.data?.generatedAt;
    }
  }, [recommendationsQuery.data?.generatedAt]);
  const recommendedForYou = useMemo(
    () => withoutHiddenRecommendations(recommendationsQuery.data?.recommendedForYou ?? EMPTY_BROWSE_ITEMS, hiddenRecommendations, 'personal'),
    [hiddenRecommendations, recommendationsQuery.data?.recommendedForYou],
  );
  const peopleYouFollowWatched = useMemo(
    () =>
      withoutHiddenRecommendations(
        recommendationsQuery.data?.peopleYouFollowWatched ?? EMPTY_BROWSE_ITEMS,
        hiddenRecommendations,
        'followed_watched',
      ),
    [hiddenRecommendations, recommendationsQuery.data?.peopleYouFollowWatched],
  );
  const showRecommendedForYou =
    recommendationsQuery.isLoading || recommendationsQuery.isError || recommendedForYou.length > 0;
  const trending = trendingQuery.data?.content ?? EMPTY_MEDIA_ITEMS;
  const topRated = useMemo(
    () => uniqueMedia(topRatedQuery.data?.content ?? EMPTY_MEDIA_ITEMS, trending),
    [topRatedQuery.data?.content, trending],
  );
  const recentlyAdded = useMemo(
    () => uniqueMedia(recentlyAddedQuery.data?.content ?? EMPTY_MEDIA_ITEMS, [...trending, ...topRated]),
    [recentlyAddedQuery.data?.content, topRated, trending],
  );
  const seasonal = useMemo(
    () =>
      uniqueMedia(
        (seasonalQuery.data?.content ?? EMPTY_MEDIA_ITEMS).filter((item) => item.mediaType === 'tv'),
        [...trending, ...topRated, ...recentlyAdded],
      ),
    [recentlyAdded, seasonalQuery.data?.content, topRated, trending],
  );
  const allSections = useMemo(
    () => [...recommendedForYou, ...peopleYouFollowWatched, ...trending, ...topRated, ...recentlyAdded, ...seasonal],
    [peopleYouFollowWatched, recentlyAdded, recommendedForYou, seasonal, topRated, trending],
  );
  const genreOptions = useMemo(() => uniqueGenres(allSections), [allSections]);
  const yearOptions = useMemo(() => uniqueYears(allSections), [allSections]);
  const hasActiveFilters =
    searchValue.trim().length > 0 || genreValue !== 'all' || yearValue !== 'all' || formatValue !== 'all';
  const filteredRecommendedForYou = useMemo(
    () => filterBrowseItems(recommendedForYou, deferredFilters),
    [deferredFilters, recommendedForYou],
  );
  const filteredPeopleYouFollowWatched = useMemo(
    () => filterBrowseItems(peopleYouFollowWatched, deferredFilters),
    [deferredFilters, peopleYouFollowWatched],
  );
  const filteredTrending = useMemo(() => filterBrowseItems(trending, deferredFilters), [deferredFilters, trending]);
  const filteredTopRated = useMemo(() => filterBrowseItems(topRated, deferredFilters), [deferredFilters, topRated]);
  const filteredRecentlyAdded = useMemo(
    () => filterBrowseItems(recentlyAdded, deferredFilters),
    [deferredFilters, recentlyAdded],
  );
  const filteredSeasonal = useMemo(() => filterBrowseItems(seasonal, deferredFilters), [deferredFilters, seasonal]);
  const liveSearchResults = useMemo(
    () => (searchQuery.data?.content ?? []).filter(isMediaSearchResult),
    [searchQuery.data],
  );
  const filteredLiveSearchResults = useMemo(
    () =>
      filterLiveSearchItems(liveSearchResults, {
        yearValue: deferredYearValue,
        formatValue: deferredFormatValue,
      }),
    [deferredFormatValue, deferredYearValue, liveSearchResults],
  );
  const logRecommendationEvent = useCallback(
    (
      eventType: 'impression' | 'open' | 'not_interested',
      item: BrowseMediaItem,
      section: RecommendationSectionKey,
      rank: number,
    ) => {
      void recordRecommendationEvent({
        eventType,
        mediaType: item.mediaType,
        tmdbId: item.id,
        section,
        rank,
        reasonCode: item.reasonCode ?? null,
        requestId: recommendationRequestIdRef.current,
      });
    },
    [],
  );
  const logImpressions = useCallback(
    (items: BrowseMediaItem[], section: RecommendationSectionKey) => {
      const batch: RecommendationEventRequest[] = [];
      items.forEach((item, index) => {
        const rank = index + 1;
        const key = `${recommendationRequestIdRef.current}-${section}-${item.mediaType}-${item.id}`;
        if (loggedImpressionsRef.current.has(key)) {
          return;
        }
        loggedImpressionsRef.current.add(key);
        batch.push({
          eventType: 'impression',
          mediaType: item.mediaType,
          tmdbId: item.id,
          section,
          rank,
          reasonCode: item.reasonCode ?? null,
          requestId: recommendationRequestIdRef.current,
        });
      });
      if (batch.length > 0) {
        void recordRecommendationEventsBatch(batch);
      }
    },
    [],
  );
  useEffect(() => {
    logImpressions(filteredRecommendedForYou, 'personal');
  }, [filteredRecommendedForYou, logImpressions]);
  useEffect(() => {
    logImpressions(filteredPeopleYouFollowWatched, 'followed_watched');
  }, [filteredPeopleYouFollowWatched, logImpressions]);
  const handleRecommendationOpen = useCallback(
    (item: BrowseMediaItem, section: RecommendationSectionKey, rank: number) => {
      logRecommendationEvent('open', item, section, rank);
    },
    [logRecommendationEvent],
  );
  const handleNotInterested = useCallback(
    (item: BrowseMediaItem, section: RecommendationSectionKey, rank: number) => {
      setHiddenRecommendations((current) => new Set(current).add(recommendationKey(item, section)));
      void recordRecommendationEvent({
        eventType: 'not_interested',
        mediaType: item.mediaType,
        tmdbId: item.id,
        section,
        rank,
        reasonCode: item.reasonCode ?? null,
        requestId: recommendationRequestIdRef.current,
      }).finally(() => {
        void queryClient.invalidateQueries({ queryKey: ['recommendations', 'browse'] });
      });
    },
    [queryClient],
  );

  const browseDescription =
    'Browse the movies and TV shows QuackTrack members are tracking, rating, and reviewing, and add them to your watchlist.';
  const jsonLdItems = useMemo(
    () =>
      canonicalPath === '/'
        ? [buildWebsiteJsonLd(), buildOrganizationJsonLd()]
        : [
            {
              '@context': 'https://schema.org',
              '@type': 'CollectionPage',
              name: 'Browse Movies & TV Shows',
              description: browseDescription,
              url: absoluteSeoUrl('/browse'),
            },
            buildBreadcrumbJsonLd([
              { name: 'Home', path: '/' },
              { name: 'Browse', path: '/browse' },
            ]),
          ],
    [canonicalPath],
  );

  return (
    <main className="container page-shell" aria-busy={filtersPending}>
      <Seo
        title={canonicalPath === '/' ? 'QuackTrack | Track Movies, TV Shows & Discover What to Watch' : 'Browse Movies & TV Shows | QuackTrack'}
        description={
          canonicalPath === '/'
            ? 'Track movies and TV shows on QuackTrack, discover what to watch next, follow community reviews, and keep your watchlist in one place.'
            : browseDescription
        }
        canonicalPath={canonicalPath}
        type="website"
      />
      <JsonLd items={jsonLdItems} />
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

      {liveSearchActive ? (
        <CatalogSection
          title="Search results"
          moreLabel="Live from TMDB"
          items={filteredLiveSearchResults}
          isLoading={searchQuery.isLoading || trimmedSearchText !== debouncedSearchText}
          isError={searchQuery.isError}
          loadingLabel="Searching live titles..."
          errorLabel="Live search failed."
          emptyLabel="No titles found for this search."
          priorityFirstRow
        />
      ) : (
        <>
          {showRecommendedForYou && (
            <CatalogSection
              title="Recommended for you"
              moreLabel="Based on your library"
              items={filteredRecommendedForYou}
              recommendationSection="personal"
              onRecommendationOpen={handleRecommendationOpen}
              onNotInterested={handleNotInterested}
              isLoading={recommendationsQuery.isLoading}
              isError={recommendationsQuery.isError}
              loadingLabel="Loading personalized recommendations..."
              errorLabel="Personalized recommendations failed to load."
              emptyLabel="No recommended titles match the current filters."
              priorityFirstRow
            />
          )}

          {peopleYouFollowWatched.length > 0 && (
            <CatalogSection
              title="People you follow watched"
              moreLabel="Social picks"
              items={filteredPeopleYouFollowWatched}
              recommendationSection="followed_watched"
              onRecommendationOpen={handleRecommendationOpen}
              onNotInterested={handleNotInterested}
              isLoading={recommendationsQuery.isLoading}
              isError={recommendationsQuery.isError}
              emptyLabel="No followed-user titles match the current filters."
            />
          )}

          <CatalogSection
            title="Trending now"
            moreLabel="Live from TMDB"
            items={filteredTrending}
            isLoading={trendingQuery.isLoading}
            isError={trendingQuery.isError}
            emptyLabel="No trending titles match the current filters."
            ranked
            priorityFirstRow={!showRecommendedForYou && peopleYouFollowWatched.length === 0}
          />

          <CatalogSection
            title="Top rated"
            moreLabel="Fan favorites"
            items={filteredTopRated}
            isLoading={topRatedQuery.isLoading}
            isError={topRatedQuery.isError}
            emptyLabel="No top-rated titles match the current filters."
          />

          <CatalogSection
            title="Recently added"
            moreLabel="Latest releases"
            items={filteredRecentlyAdded}
            isLoading={recentlyAddedQuery.isLoading}
            isError={recentlyAddedQuery.isError}
            emptyLabel="No recent releases match the current filters."
          />

          <CatalogSection
            title="Popular this season"
            moreLabel="TV spotlight"
            items={filteredSeasonal}
            isLoading={seasonalQuery.isLoading}
            isError={seasonalQuery.isError}
            emptyLabel="No seasonal titles match the current filters."
          />
        </>
      )}
    </main>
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
        <h1 style={{ margin: 0, fontSize: 34, lineHeight: 1.08, letterSpacing: '-0.03em' }}>Discover movies and TV</h1>
        <p style={{ margin: '10px 0 0', maxWidth: 620, color: 'var(--text-dim)', fontSize: 14, lineHeight: 1.6 }}>
          Track what you watch, keep a focused watchlist, and use community reviews to find your next movie or show.
        </p>
      </div>

      <div className="browse-filters">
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
          <button className="btn phone-full-width" type="button" onClick={onReset} style={{ height: 46 }}>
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
  recommendationSection,
  onRecommendationOpen,
  onNotInterested,
  isLoading,
  isError,
  loadingLabel,
  errorLabel,
  emptyLabel,
  ranked = false,
  priorityFirstRow = false,
}: {
  title: string;
  moreLabel: string;
  items: BrowseMediaItem[];
  recommendationSection?: RecommendationSectionKey;
  onRecommendationOpen?: (item: BrowseMediaItem, section: RecommendationSectionKey, rank: number) => void;
  onNotInterested?: (item: BrowseMediaItem, section: RecommendationSectionKey, rank: number) => void;
  isLoading: boolean;
  isError: boolean;
  loadingLabel?: string;
  errorLabel?: string;
  emptyLabel: string;
  ranked?: boolean;
  priorityFirstRow?: boolean;
}) {
  return (
    <section style={{ marginBottom: 52 }}>
      <div className="section-head" style={{ marginBottom: 18 }}>
        <h2>{title}</h2>
        <span className="more">{moreLabel}</span>
      </div>
      <CatalogGrid
        items={items}
        isLoading={isLoading}
        isError={isError}
        loadingLabel={loadingLabel}
        errorLabel={errorLabel}
        emptyLabel={emptyLabel}
        ranked={ranked}
        priorityFirstRow={priorityFirstRow}
        recommendationSection={recommendationSection}
        onRecommendationOpen={onRecommendationOpen}
        onNotInterested={onNotInterested}
      />
    </section>
  );
}

function CatalogGrid({
  items,
  isLoading,
  isError,
  loadingLabel = 'Loading live catalog cards…',
  errorLabel = 'Live catalog results are temporarily unavailable.',
  emptyLabel,
  ranked = false,
  priorityFirstRow = false,
  recommendationSection,
  onRecommendationOpen,
  onNotInterested,
}: {
  items: BrowseMediaItem[];
  isLoading: boolean;
  isError: boolean;
  loadingLabel?: string;
  errorLabel?: string;
  emptyLabel: string;
  ranked?: boolean;
  priorityFirstRow?: boolean;
  recommendationSection?: RecommendationSectionKey;
  onRecommendationOpen?: (item: BrowseMediaItem, section: RecommendationSectionKey, rank: number) => void;
  onNotInterested?: (item: BrowseMediaItem, section: RecommendationSectionKey, rank: number) => void;
}) {
  if (isLoading) {
    return <CatalogState label={loadingLabel} />;
  }

  if (isError) {
    return <CatalogState label={errorLabel} />;
  }

  if (items.length === 0) {
    return <CatalogState label={emptyLabel} />;
  }

  return (
    <div className="catalog-grid">
      {items.map((item, index) => {
        const recommendationRank = index + 1;
        return (
          <div key={`${item.mediaType}-${item.id}`} style={{ position: 'relative', minWidth: 0 }}>
            <CatalogPosterCard
              media={item}
              rank={ranked ? index + 1 : undefined}
              reason={item.reason}
              priority={priorityFirstRow && index < 5}
              onOpen={
                recommendationSection
                  ? () => onRecommendationOpen?.(item, recommendationSection, recommendationRank)
                  : undefined
              }
            />
            {recommendationSection && onNotInterested ? (
              <button
                type="button"
                aria-label={`Not for me? ${item.title}`}
                title="Hide this recommendation"
                onClick={() => onNotInterested(item, recommendationSection, recommendationRank)}
                style={{
                  position: 'absolute',
                  top: 8,
                  right: 8,
                  border: '1px solid rgba(255,255,255,0.22)',
                  background: 'rgba(8, 10, 8, 0.76)',
                  color: 'rgba(255,255,255,0.9)',
                  borderRadius: 999,
                  padding: '5px 8px',
                  fontSize: 11,
                  lineHeight: 1,
                  cursor: 'pointer',
                  boxShadow: 'var(--shadow)',
                }}
              >
                Not for me?
              </button>
            ) : null}
          </div>
        );
      })}
    </div>
  );
}

function CatalogState({ label }: { label: string }) {
  return (
    <div className="card" data-nosnippet="" style={{ padding: 20, color: 'var(--text-dim)' }}>
      {label}
    </div>
  );
}

function uniqueMedia(items: MediaSummary[], seenItems: MediaSummary[]) {
  const seen = new Set(seenItems.map((item) => `${item.mediaType}-${item.id}`));
  return items.filter((item) => !seen.has(`${item.mediaType}-${item.id}`));
}

function uniqueGenres(items: BrowseMediaItem[]) {
  return [...new Set(items.flatMap((item) => item.genreNames ?? []))].sort((left, right) => left.localeCompare(right));
}

function uniqueYears(items: BrowseMediaItem[]) {
  return [...new Set(items.map((item) => item.releaseYear).filter((value): value is number => typeof value === 'number'))].sort(
    (left, right) => right - left,
  );
}

function filterBrowseItems(
  items: BrowseMediaItem[],
  filters: {
    genreValue: string;
    yearValue: string;
    formatValue: 'all' | 'movie' | 'tv';
  },
) {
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

    return true;
  });
}

function filterLiveSearchItems(
  items: MediaSearchResult[],
  filters: {
    yearValue: string;
    formatValue: 'all' | 'movie' | 'tv';
  },
) {
  return items.filter((item) => {
    if (filters.formatValue !== 'all' && item.mediaType !== filters.formatValue) {
      return false;
    }

    if (filters.yearValue !== 'all' && String(item.releaseYear ?? '') !== filters.yearValue) {
      return false;
    }

    return true;
  });
}

function isMediaSearchResult(result: SearchResult): result is MediaSearchResult {
  return result.resultType === 'media';
}

function withoutHiddenRecommendations(items: BrowseMediaItem[], hidden: Set<string>, section: RecommendationSectionKey) {
  return items.filter((item) => !hidden.has(recommendationKey(item, section)));
}

function recommendationKey(item: BrowseMediaItem, section: RecommendationSectionKey) {
  return `${section}-${item.mediaType}-${item.id}`;
}

function randomRequestId() {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID();
  }
  return `recommendation-${Date.now()}-${Math.random().toString(16).slice(2)}`;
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
