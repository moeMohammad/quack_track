import { useRef, useState } from 'react';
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
  const [imageError, setImageError] = useState<string | null>(null);
  const [exporting, setExporting] = useState(false);
  const [dragging, setDragging] = useState(false);
  const dragStartRef = useRef<{
    pointerId: number;
    clientX: number;
    clientY: number;
    positionX: number;
    positionY: number;
  } | null>(null);

  const previewSpec = naturalSize
    ? computeCroppedDrawSpec({
        sourceWidth: naturalSize.width,
        sourceHeight: naturalSize.height,
        viewportWidth: config.previewWidth,
        viewportHeight: config.previewHeight,
        zoom,
        positionX,
        positionY,
      })
    : null;

  const reset = () => {
    setZoom(1);
    setPositionX(50);
    setPositionY(50);
  };

  const onPointerDown = (event: React.PointerEvent<HTMLDivElement>) => {
    if (!previewSpec) {
      return;
    }
    dragStartRef.current = {
      pointerId: event.pointerId,
      clientX: event.clientX,
      clientY: event.clientY,
      positionX,
      positionY,
    };
    setDragging(true);
    event.currentTarget.setPointerCapture(event.pointerId);
  };

  const onPointerMove = (event: React.PointerEvent<HTMLDivElement>) => {
    const drag = dragStartRef.current;
    if (!drag || drag.pointerId !== event.pointerId || !previewSpec) {
      return;
    }

    const overflowX = Math.max(0, previewSpec.drawWidth - config.previewWidth);
    const overflowY = Math.max(0, previewSpec.drawHeight - config.previewHeight);
    // Pointer distances include the page zoom, the preview sizes do not.
    const pageZoom = event.currentTarget.getBoundingClientRect().height / config.previewHeight;
    const deltaX = (event.clientX - drag.clientX) / pageZoom;
    const deltaY = (event.clientY - drag.clientY) / pageZoom;

    setPositionX(clampPercent(drag.positionX - (overflowX > 0 ? (deltaX / overflowX) * 100 : 0)));
    setPositionY(clampPercent(drag.positionY - (overflowY > 0 ? (deltaY / overflowY) * 100 : 0)));
  };

  const onPointerUp = (event: React.PointerEvent<HTMLDivElement>) => {
    if (dragStartRef.current?.pointerId === event.pointerId) {
      dragStartRef.current = null;
      setDragging(false);
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
  };

  const save = async () => {
    setExporting(true);
    setImageError(null);
    try {
      const blob = await renderProfileMediaBlob({
        imageUrl: sourceUrl,
        slot,
        zoom,
        positionX,
        positionY,
      });
      await onSave(slot, blob);
    } catch (err) {
      setImageError(err instanceof Error ? err.message : 'Could not crop this image.');
    } finally {
      setExporting(false);
    }
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="Edit image"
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
            <h2 style={{ margin: 0, fontSize: 24, letterSpacing: '-0.02em' }}>Edit image</h2>
            <p style={{ margin: '6px 0 0', color: 'var(--text-dim)', fontSize: 13 }}>
              Drag to reposition and zoom to crop the final {slot}.
            </p>
          </div>
          <button
            type="button"
            className="btn btn-ghost"
            onClick={onCancel}
            disabled={saving || exporting}
            aria-label="Close editor"
            style={{ width: 40, height: 40, padding: 0, borderRadius: 999 }}
          >
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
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
            onPointerDown={onPointerDown}
            onPointerMove={onPointerMove}
            onPointerUp={onPointerUp}
            onPointerCancel={onPointerUp}
            style={{
              width: config.previewWidth,
              height: config.previewHeight,
              borderRadius: slot === 'avatar' ? '50%' : 18,
              overflow: 'hidden',
              position: 'relative',
              background: 'var(--bg-hover)',
              boxShadow: 'inset 0 0 0 1px rgba(255,255,255,0.04)',
              outline: '3px solid rgba(255,255,255,0.96)',
              cursor: dragging ? 'grabbing' : 'grab',
              touchAction: 'none',
              userSelect: 'none',
            }}
          >
            <img
              src={sourceUrl}
              alt={`Selected profile ${slot} preview`}
              width={config.previewWidth}
              height={config.previewHeight}
              onLoad={(event) =>
                setNaturalSize({
                  width: event.currentTarget.naturalWidth,
                  height: event.currentTarget.naturalHeight,
                })
              }
              onError={() => setImageError('This image could not be read. Choose a different file.')}
              style={{
                position: 'absolute',
                left: previewSpec ? previewSpec.offsetX : 0,
                top: previewSpec ? previewSpec.offsetY : 0,
                width: previewSpec ? previewSpec.drawWidth : '100%',
                height: previewSpec ? previewSpec.drawHeight : '100%',
                objectFit: 'cover',
                maxWidth: 'none',
                pointerEvents: 'none',
              }}
            />
          </div>
        </div>

        <div style={{ display: 'grid', gap: 14 }}>
          <label style={{ display: 'grid', gap: 6 }}>
            <span style={{ fontSize: 12, color: 'var(--text-mute)', textTransform: 'uppercase', letterSpacing: '0.08em' }}>
              Zoom
            </span>
            <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                <path d="M4 20h16M6 16l4-4 2 2 6-6" />
              </svg>
              <input
                aria-label="Zoom"
                type="range"
                min="1"
                max="3"
                step="0.01"
                value={zoom}
                onChange={(event) => setZoom(Number(event.currentTarget.value))}
                style={{ flex: 1 }}
              />
              <button
                type="button"
                className="btn btn-ghost"
                onClick={reset}
                disabled={saving || exporting}
                aria-label="Reset crop"
                style={{ width: 38, height: 38, padding: 0, borderRadius: 10 }}
              >
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                  <path d="M3 12a9 9 0 1 0 3-6.7" />
                  <path d="M3 3v6h6" />
                </svg>
              </button>
            </div>
          </label>
          <button
            type="button"
            onClick={reset}
            disabled={saving || exporting}
            style={{
              justifySelf: 'start',
              padding: 0,
              color: 'var(--accent)',
              fontSize: 13,
              fontWeight: 500,
            }}
          >
            Reset
          </button>
        </div>

        {(imageError ?? error) && (
          <div role="alert" style={{ fontSize: 13, color: 'var(--danger)' }}>
            {imageError ?? error}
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
            disabled={!naturalSize || saving || exporting}
          >
            {saving ? 'Uploading…' : exporting ? 'Rendering…' : 'Apply'}
          </button>
        </div>
      </div>
    </div>
  );
}

function clampPercent(value: number) {
  return Math.min(100, Math.max(0, value));
}
