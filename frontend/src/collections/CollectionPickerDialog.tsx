import { useState } from 'react';
import type { MediaType, MediaVariant } from '../types';
import type { CollectionSummary } from './api';
import { CollectionForm } from './CollectionForm';
import { FolderPlusIcon } from './FolderPlusIcon';
import {
  useAddCollectionItem,
  useCreateCollection,
  useMyCollectionsForMedia,
  useRemoveCurrentMediaFromCollection,
} from './queryHooks';

interface Props {
  open: boolean;
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  tmdbId: number;
  title: string;
  onClose: () => void;
}

export function CollectionPickerDialog({ open, mediaType, mediaVariant = 'main', tmdbId, title, onClose }: Props) {
  const query = useMyCollectionsForMedia(mediaType, tmdbId, open, mediaVariant);
  const collections = query.data ?? [];
  const create = useCreateCollection();
  const add = useAddCollectionItem();
  const removeCurrent = useRemoveCurrentMediaFromCollection(mediaType, tmdbId, mediaVariant);
  const [creating, setCreating] = useState(false);

  if (!open) {
    return null;
  }

  return (
    <div
      role="presentation"
      style={{
        position: 'fixed',
        inset: 0,
        zIndex: 300,
        background: 'rgba(0,0,0,0.62)',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        padding: 18,
      }}
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) {
          onClose();
        }
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={`Collections for ${title}`}
        className="card"
        style={{
          width: 'min(560px, 100%)',
          maxHeight: 'min(720px, calc(100vh - 36px))',
          overflow: 'auto',
          padding: 20,
          boxShadow: '0 24px 80px rgba(0,0,0,0.42)',
        }}
      >
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 16 }}>
          <div>
            <h2 style={{ margin: 0, fontSize: 20, fontWeight: 700, letterSpacing: '-0.01em' }}>Collections</h2>
            <div style={{ color: 'var(--text-mute)', fontSize: 12, marginTop: 4 }}>{title}</div>
          </div>
          <button className="btn btn-ghost" type="button" onClick={onClose} aria-label="Close collections">
            <CloseIcon />
          </button>
        </div>

        <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: 18 }}>
          <button className="btn" type="button" onClick={() => setCreating((value) => !value)}>
            <FolderPlusIcon />
            New collection
          </button>
        </div>

        {creating && (
          <CollectionForm
            submitLabel="Create and add"
            fallbackError="Could not create collection"
            inDialog
            style={{
              display: 'grid',
              gap: 10,
              marginTop: 14,
              padding: 14,
              borderRadius: 8,
              background: 'var(--bg-card)',
              border: '1px solid var(--border-soft)',
            }}
            onSubmit={async (input) => {
              const collection = await create.mutateAsync(input);
              await add.mutateAsync({ collectionId: collection.id, item: { mediaType, tmdbId, mediaVariant } });
              setCreating(false);
            }}
            onCancel={() => setCreating(false)}
          />
        )}

        {query.isLoading && (
          <div style={{ padding: '18px 0', color: 'var(--text-dim)', fontSize: 14 }}>
            Loading collections...
          </div>
        )}

        {!query.isLoading && collections.length === 0 && (
          <div style={{ padding: '22px 0', color: 'var(--text-dim)', fontSize: 14 }}>
            No collections yet.
          </div>
        )}

        {collections.length > 0 && (
          <div style={{ display: 'grid', gap: 10, marginTop: 14 }}>
            {collections.map((collection) => (
              <CollectionPickerRow
                key={collection.id}
                collection={collection}
                pending={add.isPending || removeCurrent.isPending}
                onAdd={() => add.mutate({ collectionId: collection.id, item: { mediaType, tmdbId, mediaVariant } })}
                onRemove={() => removeCurrent.mutate(collection)}
              />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

function CollectionPickerRow({
  collection,
  pending,
  onAdd,
  onRemove,
}: {
  collection: CollectionSummary;
  pending: boolean;
  onAdd: () => void;
  onRemove: () => void;
}) {
  const included = collection.containsRequestedMedia === true;
  return (
    <div
      className="collection-picker-row"
      style={{
        padding: 12,
        borderRadius: 8,
        background: 'var(--bg-card)',
        border: '1px solid var(--border-soft)',
      }}
    >
      <div style={{ minWidth: 0 }}>
        <div
          style={{
            fontSize: 14,
            fontWeight: 650,
            overflow: 'hidden',
            textOverflow: 'ellipsis',
            whiteSpace: 'nowrap',
          }}
        >
          {collection.name}
        </div>
        <div style={{ color: 'var(--text-mute)', fontSize: 12, marginTop: 3 }}>
          {collection.itemCount.toLocaleString()} {collection.itemCount === 1 ? 'title' : 'titles'}
        </div>
      </div>
      <button
        className={included ? 'btn' : 'btn btn-primary'}
        type="button"
        onClick={included ? onRemove : onAdd}
        disabled={pending}
      >
        {included ? `Remove from ${collection.name}` : `Add to ${collection.name}`}
      </button>
    </div>
  );
}

function CloseIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4">
      <path d="M6 6l12 12M18 6 6 18" />
    </svg>
  );
}
