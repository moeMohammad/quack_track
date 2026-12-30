import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { isNotFoundError } from '../api/client';
import { useCatalogSearch } from '../catalog/queryHooks';
import { LoadError } from '../components/LoadError';
import { PosterImage } from '../components/PosterImage';
import { useDebouncedValue } from '../components/useDebouncedValue';
import { isMediaSearchResult, tmdbImageUrl } from '../catalog/utils';
import { buildCollectionHref, buildEntryHref, buildUserHref } from '../routing/seoUrls';
import { JsonLd } from '../seo/JsonLdScript';
import { buildBreadcrumbJsonLd, buildCollectionJsonLd } from '../seo/jsonLd';
import { Seo } from '../seo/Seo';
import { collectionRobots } from '../seo/robots';
import { plainTextSummary } from '../seo/utils';
import { posterHatch } from '../utils';
import type { MediaSearchResult, MediaType, MediaVariant } from '../types';
import type { CollectionDetail, CollectionItem } from './api';
import { ActionError } from './ActionError';
import { CollectionForm } from './CollectionForm';
import { inputStyle } from './inputStyle';
import {
  useAddCollectionItem,
  useCollectionDetail,
  useDeleteCollection,
  useRemoveCollectionItem,
  useReorderCollectionItems,
  useUpdateCollection,
} from './queryHooks';

export function CollectionPage() {
  const { username, collectionSlug } = useParams<{ username: string; collectionSlug: string }>();
  const query = useCollectionDetail(username, collectionSlug);

  if (query.isLoading) {
    return <CenteredState title="Loading collection..." />;
  }

  if (!username || !collectionSlug || isNotFoundError(query.error)) {
    return <CenteredState title="Collection not found." robots="noindex,noarchive" />;
  }

  if (!query.data) {
    return (
      <div className="container page-shell">
        <LoadError message="Could not load this collection." onRetry={() => void query.refetch()} />
      </div>
    );
  }

  return <CollectionDetailView username={username} collectionSlug={collectionSlug} detail={query.data} />;
}

function CollectionDetailView({ username, collectionSlug, detail }: { username: string; collectionSlug: string; detail: CollectionDetail }) {
  const navigate = useNavigate();
  const update = useUpdateCollection(detail.id);
  const [editing, setEditing] = useState(false);
  const [search, setSearch] = useState('');
  const [resultsOpen, setResultsOpen] = useState(false);
  const searchInputRef = useRef<HTMLInputElement | null>(null);
  const debouncedSearch = useDebouncedValue(search.trim());
  const searchQuery = useCatalogSearch(debouncedSearch);
  const mediaResults = (searchQuery.data?.content ?? []).filter(isMediaSearchResult);
  const existingMediaKeys = new Set(
    detail.items.map((item) => mediaKey(item.mediaType, item.tmdbId, item.mediaVariant)),
  );

  useEffect(() => {
    if (!resultsOpen) {
      return undefined;
    }

    const handlePointerDown = (event: PointerEvent) => {
      const target = event.target;
      if (target === searchInputRef.current || isCollectionResultActionTarget(target)) {
        return;
      }
      setResultsOpen(false);
    };

    document.addEventListener('pointerdown', handlePointerDown);
    return () => document.removeEventListener('pointerdown', handlePointerDown);
  }, [resultsOpen]);

  const description = plainTextSummary(
    detail.description,
    `${detail.name} is a ${detail.owner.username} collection with ${detail.itemCount} titles on QuackTrack.`,
  );
  const firstPosterPath = detail.items[0]?.posterPath ?? null;
  const imageUrl = tmdbImageUrl(firstPosterPath, 'w500') ?? detail.owner.avatarUrl;

  const handleSearchBlur = (event: React.FocusEvent<HTMLInputElement>) => {
    const nextFocus = event.relatedTarget;
    if (isCollectionResultActionTarget(nextFocus)) {
      return;
    }
    setResultsOpen(false);
  };

  const canonicalPath = buildCollectionHref(detail.owner.username, detail.slug);
  const ownerPath = buildUserHref(detail.owner.username);

  return (
    <main className="container page-shell">
      <Seo
        title={`${detail.name} by ${detail.owner.username} | QuackTrack`}
        description={description}
        canonicalPath={canonicalPath}
        imageUrl={imageUrl}
        robots={collectionRobots(detail.visibility, detail.itemCount)}
      />
      <JsonLd
        items={[
          buildCollectionJsonLd({
            name: detail.name,
            description,
            ownerUsername: detail.owner.username,
            itemCount: detail.itemCount,
            canonicalPath,
            imageUrl,
          }),
          buildBreadcrumbJsonLd([
            { name: 'Home', path: '/' },
            { name: detail.owner.username, path: ownerPath },
            { name: detail.name, path: canonicalPath },
          ]),
        ]}
      />
      <div className="collection-page-head">
        <div style={{ minWidth: 0 }}>
          <Link
            to={`${buildUserHref(username)}/collections`}
            className="btn btn-ghost"
            style={{
              width: 'fit-content',
              padding: '7px 10px',
              color: 'var(--text-dim)',
              fontSize: 13,
              textDecoration: 'none',
            }}
          >
            <ArrowLeftIcon />
            Back to collections
          </Link>
          <h1
            style={{
              margin: '10px 0 8px',
              fontSize: 34,
              lineHeight: 1.1,
              fontWeight: 700,
              letterSpacing: '-0.02em',
            }}
          >
            {detail.name}
          </h1>
          {detail.description && (
            <p style={{ margin: 0, maxWidth: 680, color: 'var(--text-dim)', fontSize: 15, lineHeight: 1.65 }}>
              {detail.description}
            </p>
          )}
          <div style={{ marginTop: 12, color: 'var(--text-mute)', fontSize: 12 }}>
            {detail.itemCount.toLocaleString()} {detail.itemCount === 1 ? 'title' : 'titles'} by{' '}
            <Link
              to={buildUserHref(detail.owner.username)}
              style={{ color: 'inherit', textDecoration: 'none' }}
            >
              {detail.owner.username}
            </Link>
          </div>
        </div>

        {detail.ownedByViewer && (
          <OwnerActions
            editing={editing}
            onEdit={() => setEditing(true)}
            onDelete={() => navigate(`${buildUserHref(username)}/collections`)}
            collectionId={detail.id}
          />
        )}
      </div>

      {detail.ownedByViewer && editing && (
        <CollectionForm
          initial={detail}
          submitLabel="Save"
          fallbackError="Could not update collection"
          style={{ padding: 18, marginTop: 24 }}
          onSubmit={async (input) => {
            const { slug } = await update.mutateAsync(input);
            setEditing(false);
            if (slug !== collectionSlug) {
              navigate(buildCollectionHref(username, slug));
            }
          }}
          onCancel={() => setEditing(false)}
        />
      )}

      {detail.ownedByViewer && (
        <section className="card" style={{ padding: 18, marginTop: 28, marginBottom: 28 }}>
          <div className="section-head" style={{ marginBottom: 12 }}>
            <h2>Add title</h2>
          </div>
          <div>
            <input
              ref={searchInputRef}
              aria-label="Search titles to add"
              value={search}
              onFocus={() => {
                if (search.trim()) {
                  setResultsOpen(true);
                }
              }}
              onChange={(event) => {
                setSearch(event.target.value);
                setResultsOpen(true);
              }}
              onBlur={handleSearchBlur}
              placeholder="Search shows and movies"
              style={{ ...inputStyle, maxWidth: 420 }}
            />
            {resultsOpen && mediaResults.length > 0 && (
              <div style={{ display: 'grid', gap: 8, marginTop: 12, maxWidth: 620 }}>
                {mediaResults.slice(0, 5).map((result) => {
                  const resultKey = mediaKey(result.mediaType, result.id);
                  return (
                    <SearchResultRow
                      key={resultKey}
                      result={result}
                      collectionId={detail.id}
                      added={existingMediaKeys.has(resultKey)}
                    />
                  );
                })}
              </div>
            )}
          </div>
        </section>
      )}

      {detail.items.length === 0 ? (
        <div className="card" style={{ padding: 36, textAlign: 'center', color: 'var(--text-dim)' }}>
          This collection is empty.
        </div>
      ) : (
        <div className="collection-grid">
          {detail.items.map((item, index) => (
            <CollectionPosterCard
              key={item.id}
              item={item}
              collectionId={detail.id}
              allItems={detail.items}
              index={index}
              canEdit={detail.ownedByViewer}
            />
          ))}
        </div>
      )}
    </main>
  );
}

function OwnerActions({
  editing,
  onEdit,
  onDelete,
  collectionId,
}: {
  editing: boolean;
  onEdit: () => void;
  onDelete: () => void;
  collectionId: string;
}) {
  const deleteMutation = useDeleteCollection(collectionId);

  const handleDelete = () => {
    if (!window.confirm('Delete this collection?')) {
      return;
    }
    deleteMutation.mutate(undefined, { onSuccess: onDelete });
  };

  return (
    <div style={{ flexShrink: 0 }}>
      <div className="owner-actions">
        <button className="btn" type="button" onClick={onEdit} disabled={editing}>
          Edit
        </button>
        <button className="btn" type="button" onClick={handleDelete} disabled={deleteMutation.isPending}>
          Delete
        </button>
      </div>
      <ActionError error={deleteMutation.error} />
    </div>
  );
}

function SearchResultRow({
  result,
  collectionId,
  added,
}: {
  result: MediaSearchResult;
  collectionId: string;
  added: boolean;
}) {
  const add = useAddCollectionItem();
  const imageUrl = tmdbImageUrl(result.posterPath, 'w92');
  const disabled = added || add.isPending;

  return (
    <div
      className="collection-search-row"
      style={{
        padding: 8,
        borderRadius: 8,
        background: added ? 'var(--bg-elev)' : 'var(--bg-card)',
        opacity: added ? 0.72 : 1,
      }}
    >
      <div
        style={{
          width: 34,
          height: 50,
          borderRadius: 4,
          overflow: 'hidden',
          background: 'var(--bg-hover)',
          ...(imageUrl ? {} : posterHatch(result.mediaType === 'movie' ? 24 : 210)),
        }}
      >
        <PosterImage path={result.posterPath} size="w92" title={result.title} mediaType={result.mediaType} showTitle={false} />
      </div>
      <div style={{ minWidth: 0 }}>
        <div style={{ fontSize: 13, fontWeight: 600, overflow: 'hidden', textOverflow: 'ellipsis' }}>
          {result.title}
        </div>
        <div style={{ fontSize: 11, color: 'var(--text-mute)' }}>
          {result.mediaType === 'movie' ? 'Movie' : 'TV'} {result.releaseYear ? `· ${result.releaseYear}` : ''}
        </div>
        {!added && <ActionError error={add.error} />}
      </div>
      <button
        className="btn"
        type="button"
        data-collection-result-action="true"
        aria-label={`${added ? 'Added' : 'Add'} ${result.title}`}
        disabled={disabled}
        onClick={() =>
          add.mutate({
            collectionId,
            item: { mediaType: result.mediaType, tmdbId: result.id },
          })
        }
        onMouseDown={(event) => event.preventDefault()}
        style={added ? addedButtonStyle : addButtonStyle}
      >
        {added && <CheckIcon />}
        {added ? 'Added' : 'Add'}
      </button>
    </div>
  );
}

function CollectionPosterCard({
  item,
  collectionId,
  allItems,
  index,
  canEdit,
}: {
  item: CollectionItem;
  collectionId: string;
  allItems: CollectionItem[];
  index: number;
  canEdit: boolean;
}) {
  const imageUrl = tmdbImageUrl(item.posterPath, 'w342');
  const remove = useRemoveCollectionItem(collectionId);
  const reorder = useReorderCollectionItems(collectionId);
  const leftDisabled = index === 0 || reorder.isPending;
  const rightDisabled = index === allItems.length - 1 || reorder.isPending;
  const deleteDisabled = remove.isPending;

  const move = (direction: -1 | 1) => {
    const next = [...allItems];
    const target = index + direction;
    [next[index], next[target]] = [next[target], next[index]];
    remove.reset();
    reorder.mutate(next.map((entry) => entry.id));
  };

  return (
    <article style={{ minWidth: 0 }}>
      <Link
        to={buildEntryHref(item)}
        style={{ display: 'block', color: 'inherit', textDecoration: 'none' }}
      >
        <div
          style={{
            aspectRatio: '2 / 3',
            borderRadius: 6,
            overflow: 'hidden',
            background: 'var(--bg-hover)',
            border: '1px solid var(--border-soft)',
            ...(imageUrl ? {} : posterHatch(item.mediaType === 'movie' ? 24 : 210)),
          }}
        >
          <PosterImage path={item.posterPath} size="w342" title={item.title} mediaType={item.mediaType} />
        </div>
        <div
          style={{
            fontSize: 13,
            fontWeight: 600,
            marginTop: 8,
            overflow: 'hidden',
            textOverflow: 'ellipsis',
            whiteSpace: 'nowrap',
          }}
        >
          {item.title}
        </div>
        <div style={{ fontSize: 11, color: 'var(--text-mute)', marginTop: 3 }}>
          {item.mediaType === 'movie' ? 'Movie' : 'TV'} {item.releaseYear ? `· ${item.releaseYear}` : ''}
        </div>
      </Link>

      {canEdit && (
        <div style={{ display: 'flex', gap: 6, marginTop: 9, flexWrap: 'wrap' }}>
          <button
            className="btn collection-item-control collection-item-control-move"
            type="button"
            aria-label={`Move ${item.title} left`}
            title="Move left"
            disabled={leftDisabled}
            onClick={() => move(-1)}
            style={iconButtonStyle}
          >
            <ArrowLeftIcon />
          </button>
          <button
            className="btn collection-item-control collection-item-control-move"
            type="button"
            aria-label={`Move ${item.title} right`}
            title="Move right"
            disabled={rightDisabled}
            onClick={() => move(1)}
            style={iconButtonStyle}
          >
            <ArrowRightIcon />
          </button>
          <button
            className="btn collection-item-control collection-item-control-delete"
            type="button"
            aria-label={`Remove ${item.title}`}
            title="Remove"
            disabled={deleteDisabled}
            onClick={() => {
              reorder.reset();
              remove.mutate(item.id);
            }}
            style={iconButtonStyle}
          >
            <TrashIcon />
          </button>
        </div>
      )}
      <ActionError error={remove.error ?? reorder.error} />
    </article>
  );
}

function CenteredState({ title, robots }: { title: string; robots?: string }) {
  return (
    <div className="container page-shell" style={{ color: 'var(--text-dim)', fontSize: 14 }}>
      {robots && <Seo title={`${title} | QuackTrack`} robots={robots} />}
      {title}
    </div>
  );
}

function mediaKey(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  return `${mediaType}-${tmdbId}-${mediaVariant}`;
}

function isCollectionResultActionTarget(target: EventTarget | null): boolean {
  return target instanceof Element && Boolean(target.closest('[data-collection-result-action="true"]'));
}

function CheckIcon() {
  return (
    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.6" aria-hidden="true">
      <path d="m5 13 4 4L19 7" />
    </svg>
  );
}

function ArrowLeftIcon() {
  return (
    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4">
      <path d="M19 12H5M12 5l-7 7 7 7" />
    </svg>
  );
}

function ArrowRightIcon() {
  return (
    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4">
      <path d="M5 12h14M12 5l7 7-7 7" />
    </svg>
  );
}

function TrashIcon() {
  return (
    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2">
      <path d="M4 7h16M10 11v6M14 11v6M6 7l1 14h10l1-14M9 7V4h6v3" />
    </svg>
  );
}

const addButtonStyle: React.CSSProperties = {
  minWidth: 74,
  justifyContent: 'center',
};

const addedButtonStyle: React.CSSProperties = {
  ...addButtonStyle,
  gap: 6,
  background: 'var(--bg-hover)',
  borderColor: 'var(--border-soft)',
  color: 'var(--text-mute)',
  cursor: 'default',
};

const iconButtonStyle: React.CSSProperties = {
  width: 32,
  height: 32,
  padding: 0,
  justifyContent: 'center',
};
