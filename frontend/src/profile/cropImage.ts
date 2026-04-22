import type { ProfileMediaSlot } from './api';

export interface ProfileMediaEditorSlotConfig {
  aspect: number;
  outputWidth: number;
  outputHeight: number;
  previewWidth: number;
  previewHeight: number;
  label: string;
}

export const profileMediaEditorConfig: Record<ProfileMediaSlot, ProfileMediaEditorSlotConfig> = {
  avatar: {
    aspect: 1,
    outputWidth: 512,
    outputHeight: 512,
    previewWidth: 240,
    previewHeight: 240,
    label: 'Avatar',
  },
  banner: {
    aspect: 3,
    outputWidth: 1500,
    outputHeight: 500,
    previewWidth: 360,
    previewHeight: 120,
    label: 'Banner',
  },
};

export interface CropDrawInput {
  sourceWidth: number;
  sourceHeight: number;
  viewportWidth: number;
  viewportHeight: number;
  zoom: number;
  positionX: number;
  positionY: number;
}

export interface CropDrawSpec {
  drawWidth: number;
  drawHeight: number;
  offsetX: number;
  offsetY: number;
}

export interface RenderProfileMediaInput {
  imageUrl: string;
  slot: ProfileMediaSlot;
  zoom: number;
  positionX: number;
  positionY: number;
}

export function computeCroppedDrawSpec(input: CropDrawInput): CropDrawSpec {
  const zoom = Math.max(1, input.zoom);
  const positionX = clampPercent(input.positionX);
  const positionY = clampPercent(input.positionY);
  const baseScale = Math.max(
    input.viewportWidth / input.sourceWidth,
    input.viewportHeight / input.sourceHeight,
  );
  const scale = baseScale * zoom;
  const drawWidth = input.sourceWidth * scale;
  const drawHeight = input.sourceHeight * scale;
  const overflowX = Math.max(0, drawWidth - input.viewportWidth);
  const overflowY = Math.max(0, drawHeight - input.viewportHeight);

  return {
    drawWidth,
    drawHeight,
    offsetX: normalizeZero(-overflowX * (positionX / 100)),
    offsetY: normalizeZero(-overflowY * (positionY / 100)),
  };
}

export async function renderProfileMediaBlob(input: RenderProfileMediaInput): Promise<Blob> {
  const config = profileMediaEditorConfig[input.slot];
  const image = await loadImage(input.imageUrl);
  const canvas = document.createElement('canvas');
  canvas.width = config.outputWidth;
  canvas.height = config.outputHeight;

  const context = canvas.getContext('2d');
  if (!context) {
    throw new Error('Canvas rendering is not available');
  }

  const spec = computeCroppedDrawSpec({
    sourceWidth: image.naturalWidth,
    sourceHeight: image.naturalHeight,
    viewportWidth: config.outputWidth,
    viewportHeight: config.outputHeight,
    zoom: input.zoom,
    positionX: input.positionX,
    positionY: input.positionY,
  });

  context.drawImage(image, spec.offsetX, spec.offsetY, spec.drawWidth, spec.drawHeight);

  return await new Promise<Blob>((resolve, reject) => {
    canvas.toBlob(
      (blob) => {
        if (blob) {
          resolve(blob);
          return;
        }
        reject(new Error('Could not export cropped image'));
      },
      'image/webp',
      0.92,
    );
  });
}

function clampPercent(value: number) {
  if (!Number.isFinite(value)) {
    return 50;
  }
  return Math.min(100, Math.max(0, value));
}

function normalizeZero(value: number) {
  return Object.is(value, -0) ? 0 : value;
}

async function loadImage(imageUrl: string): Promise<HTMLImageElement> {
  const image = new Image();
  image.decoding = 'async';

  return await new Promise((resolve, reject) => {
    image.onload = () => resolve(image);
    image.onerror = () => reject(new Error('Could not load the selected image'));
    image.src = imageUrl;
  });
}
