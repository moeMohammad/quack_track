import { OverlayIconButton } from '../components/OverlayIconButton';
import type { QuickMark } from './useQuickMark';

export function QuickMarkButton({
  mark,
  variant = 'list',
  compact = false,
}: {
  mark: QuickMark;
  variant?: 'list' | 'poster';
  compact?: boolean;
}) {
  const { kind, lastWatched, canAdvance, checking, disabled, onMark } = mark;
  const isMovie = kind === 'movie-complete';
  const isPoster = variant === 'poster';
  const blocked = !canAdvance && !checking;
  const movieTitle = blocked ? 'Not released yet' : 'Mark as completed';
  const episodeTitle = blocked && lastWatched != null ? 'No new episodes aired yet' : 'Mark next episode';

  return (
    <OverlayIconButton
      icon={isMovie ? 'check' : 'plus'}
      theme={variant}
      size={isPoster ? (compact ? 34 : 26) : 22}
      iconSize={isPoster ? (compact ? 14 : 12) : 10}
      title={isMovie ? movieTitle : episodeTitle}
      label={isMovie ? 'Mark completed' : 'Mark next episode'}
      disabled={disabled}
      disabledCursor={blocked ? 'not-allowed' : 'wait'}
      onClick={onMark}
    />
  );
}
