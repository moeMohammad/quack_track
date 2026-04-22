import { useMemo, useState } from 'react';
import type { ProfileMediaSlot } from './api';
import {
  computeCroppedDrawSpec,
  profileMediaEditorConfig,
  renderProfileMediaBlob,
} from './cropImage';

interface Props {
  slot: ProfileMediaSlot;
  sourceUrl: string;
  saving: boolean;
  error: string | null;
  onCancel: () => void;
  onSave: (slot: ProfileMediaSlot, blob: Blob) => Promise<void>;
}

export function ProfileMediaEditor({ slot, sourceUrl, saving, error, onCancel, onSave }: Props) {
  const config = profileMediaEditorConfig[slot];
  const [zoom, setZoom] = useState(1);
  const [positionX, setPositionX] = useState(50);
  const [positionY, setPositionY] = useState(50);
  const [naturalSize, setNaturalSize] = useState<{ width: number; height: number } | null>(null);
  const [exporting, setExporting] = useState(false);

  const previewSpec = useMemo(() => {
    if (!naturalSize) {
      return null;
    }
    return computeCroppedDrawSpec({
      sourceWidth: naturalSize.width,
      sourceHeight: naturalSize.height,
      viewportWidth: config.previewWidth,
      viewportHeight: config.previewHeight,
      zoom,
      positionX,
      positionY,
    });
  }, [config.previewHeight, config.previewWidth, naturalSize, positionX, positionY, zoom]);

  const save = async () => {
    setExporting(true);
    try {
      const blob = await renderProfileMediaBlob({
        imageUrl: sourceUrl,
        slot,
        zoom,
        positionX,
        positionY,
      });
      await onSave(slot, blob);
    } finally {
      setExporting(false);
    }
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={`Edit ${slot} image`}
      style={{
        position: 'fixed',
        inset: 0,
        background: 'rgba(0, 0, 0, 0.72)',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        padding: 24,
        zIndex: 200,
      }}
    >
      <div
        className="card"
        style={{
          width: 'min(680px, 100%)',
          padding: 24,
          display: 'grid',
          gap: 18,
          maxHeight: 'calc(100vh - 48px)',
          overflow: 'auto',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 16 }}>
          <div>
            <h2 style={{ margin: 0, fontSize: 24, letterSpacing: '-0.02em' }}>Edit {slot}</h2>
            <p style={{ margin: '6px 0 0', color: 'var(--text-dim)', fontSize: 13 }}>
              Adjust zoom and framing before uploading the final WebP image.
            </p>
          </div>
          <button type="button" className="btn btn-ghost" onClick={onCancel} disabled={saving || exporting}>
            Close
          </button>
        </div>

        <div
          style={{
            background: 'var(--bg-elev)',
            border: '1px solid var(--border-soft)',
            borderRadius: 14,
            padding: 20,
            display: 'flex',
            justifyContent: 'center',
          }}
        >
          <div
            style={{
              width: config.previewWidth,
              height: config.previewHeight,
              borderRadius: slot === 'avatar' ? '50%' : 18,
              overflow: 'hidden',
              position: 'relative',
              background: 'var(--bg-hover)',
              boxShadow: 'inset 0 0 0 1px rgba(255,255,255,0.04)',
            }}
          >
            <img
              src={sourceUrl}
              alt=""
              onLoad={(event) =>
                setNaturalSize({
                  width: event.currentTarget.naturalWidth,
                  height: event.currentTarget.naturalHeight,
                })
              }
              style={{
                position: 'absolute',
                left: previewSpec ? previewSpec.offsetX : 0,
                top: previewSpec ? previewSpec.offsetY : 0,
                width: previewSpec ? previewSpec.drawWidth : '100%',
                height: previewSpec ? previewSpec.drawHeight : '100%',
                objectFit: 'cover',
                maxWidth: 'none',
              }}
            />
          </div>
        </div>

        <div style={{ display: 'grid', gap: 12 }}>
          <label style={{ display: 'grid', gap: 6 }}>
            <span style={{ fontSize: 12, color: 'var(--text-mute)', textTransform: 'uppercase', letterSpacing: '0.08em' }}>
              Zoom
            </span>
            <input
              aria-label="Zoom"
              type="range"
              min="1"
              max="3"
              step="0.01"
              value={zoom}
              onChange={(event) => setZoom(Number(event.currentTarget.value))}
            />
          </label>
          <label style={{ display: 'grid', gap: 6 }}>
            <span style={{ fontSize: 12, color: 'var(--text-mute)', textTransform: 'uppercase', letterSpacing: '0.08em' }}>
              Horizontal position
            </span>
            <input
              aria-label="Horizontal position"
              type="range"
              min="0"
              max="100"
              step="1"
              value={positionX}
              onChange={(event) => setPositionX(Number(event.currentTarget.value))}
            />
          </label>
          <label style={{ display: 'grid', gap: 6 }}>
            <span style={{ fontSize: 12, color: 'var(--text-mute)', textTransform: 'uppercase', letterSpacing: '0.08em' }}>
              Vertical position
            </span>
            <input
              aria-label="Vertical position"
              type="range"
              min="0"
              max="100"
              step="1"
              value={positionY}
              onChange={(event) => setPositionY(Number(event.currentTarget.value))}
            />
          </label>
        </div>

        {error && (
          <div style={{ fontSize: 13, color: 'salmon' }}>
            {error}
          </div>
        )}

        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
          <button type="button" className="btn btn-ghost" onClick={onCancel} disabled={saving || exporting}>
            Cancel
          </button>
          <button
            type="button"
            className="btn btn-primary"
            onClick={save}
            disabled={saving || exporting}
          >
            {saving ? `Uploading ${slot}…` : exporting ? 'Rendering…' : `Save ${slot}`}
          </button>
        </div>
      </div>
    </div>
  );
}
