import { useState } from 'react';
import type { NavFn } from '../types';
import { LoadError } from '../components/LoadError';
import { CollectionFolderSkeletonGrid } from '../profile/tabSkeletons';
import { CollectionFolderCard } from './CollectionFolderCard';
import { CollectionForm } from './CollectionForm';
import { FolderPlusIcon } from './FolderPlusIcon';
import { useCreateCollection, useUserCollections } from './queryHooks';

interface Props {
  username: string | null;
  isSelf: boolean;
  onNav: NavFn;
}

export function CollectionsTab({ username, isSelf, onNav }: Props) {
  const query = useUserCollections(username);
  const collections = query.data ?? [];
  const create = useCreateCollection();
  const [creating, setCreating] = useState(false);

  if (!username) {
    return <EmptyCollections label="No profile selected." onBrowse={() => onNav('browse')} />;
  }

  return (
    <div style={{ paddingBottom: 80 }}>
      <div className="section-head">
        <h2>Collections</h2>
        {isSelf && (
          <button className="btn btn-primary" type="button" onClick={() => setCreating((value) => !value)}>
            <FolderPlusIcon />
            New collection
          </button>
        )}
      </div>

      {creating && (
        <CollectionForm
          submitLabel="Create collection"
          fallbackError="Could not create collection"
          style={{ padding: 18, marginBottom: 22 }}
          onSubmit={async (input) => {
            await create.mutateAsync(input);
            setCreating(false);
          }}
          onCancel={() => setCreating(false)}
        />
      )}

      {query.isLoading && (
        <div aria-label="Loading collections" aria-busy="true">
          <CollectionFolderSkeletonGrid />
        </div>
      )}

      {query.isLoadingError && (
        <LoadError message="Could not load collections." onRetry={() => void query.refetch()} />
      )}

      {query.data?.length === 0 && (
        <EmptyCollections
          label={isSelf ? 'No collections yet' : 'No public collections yet'}
          onBrowse={() => onNav('browse')}
        />
      )}

      {collections.length > 0 && (
        <div className="collection-folder-grid">
          {collections.map((collection) => (
            <CollectionFolderCard key={collection.id} collection={collection} username={username} />
          ))}
        </div>
      )}
    </div>
  );
}

function EmptyCollections({ label, onBrowse }: { label: string; onBrowse: () => void }) {
  return (
    <div className="card" style={{ padding: 36, maxWidth: 540, margin: '0 auto', textAlign: 'center' }}>
      <div style={{ fontSize: 18, fontWeight: 600, marginBottom: 8, letterSpacing: '-0.01em' }}>
        {label}
      </div>
      <p style={{ margin: '0 0 20px', color: 'var(--text-dim)', fontSize: 13.5, lineHeight: 1.6 }}>
        Group shows and movies into a themed shelf.
      </p>
      <button className="btn btn-primary" type="button" onClick={onBrowse}>
        Browse catalog
      </button>
    </div>
  );
}
