import { describe, expect, it } from 'vitest';
import { computeCroppedDrawSpec, profileMediaEditorConfig } from './cropImage';

describe('profile media crop helpers', () => {
  it('provides slot-specific editor settings', () => {
    expect(profileMediaEditorConfig.avatar.aspect).toBe(1);
    expect(profileMediaEditorConfig.banner.aspect).toBe(3);
    expect(profileMediaEditorConfig.banner.outputWidth).toBeGreaterThan(profileMediaEditorConfig.banner.outputHeight);
  });

  it('computes a cover crop draw spec for a centered avatar', () => {
    const spec = computeCroppedDrawSpec({
      sourceWidth: 1600,
      sourceHeight: 900,
      viewportWidth: 240,
      viewportHeight: 240,
      zoom: 1,
      positionX: 50,
      positionY: 50,
    });

    expect(spec.drawWidth).toBeCloseTo(426.67, 1);
    expect(spec.drawHeight).toBeCloseTo(240, 1);
    expect(spec.offsetX).toBeCloseTo(-93.33, 1);
    expect(spec.offsetY).toBe(0);
  });

  it('moves the crop toward the lower-right as position sliders increase', () => {
    const spec = computeCroppedDrawSpec({
      sourceWidth: 1000,
      sourceHeight: 1000,
      viewportWidth: 300,
      viewportHeight: 100,
      zoom: 1.5,
      positionX: 100,
      positionY: 100,
    });

    expect(spec.offsetX).toBeCloseTo(-150, 1);
    expect(spec.offsetY).toBeCloseTo(-350, 1);
  });
});
