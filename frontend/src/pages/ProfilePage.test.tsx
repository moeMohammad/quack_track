import { QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState, type ComponentProps, type ReactNode } from 'react';
import { readFileSync } from 'node:fs';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { ProfilePage } from './ProfilePage';
import type { ProfileMediaUploadTarget } from '../profile/api';
import {
  createMatchMedia,
  createTestQueryClient,
  emptyResponse,
  failRequests,
  jsonResponse,
  movieLibraryEntry,
  requestUrl,
  showLibraryEntry,
} from '../testUtils';

const fetchMock = vi.fn<typeof fetch>();
const nativeUrl = URL;
const indexCss = readFileSync('src/index.css', 'utf8');

const profileApiMocks = vi.hoisted(() => ({
  createProfileMediaUpload: vi.fn(),
  uploadProfileMediaBlob: vi.fn(),
  completeProfileMediaUpload: vi.fn(),
}));

const cropMocks = vi.hoisted(() => ({
  renderProfileMediaBlob: vi.fn(),
}));

vi.mock('../profile/api', () => ({
  createProfileMediaUpload: profileApiMocks.createProfileMediaUpload,
  uploadProfileMediaBlob: profileApiMocks.uploadProfileMediaBlob,
  completeProfileMediaUpload: profileApiMocks.completeProfileMediaUpload,
}));

vi.mock('../profile/cropImage', async () => {
  const actual = await vi.importActual<typeof import('../profile/cropImage')>('../profile/cropImage');
  return {
    ...actual,
    renderProfileMediaBlob: cropMocks.renderProfileMediaBlob,
  };
});

describe('ProfilePage media editing', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
    vi.stubGlobal('matchMedia', createMatchMedia(false));
    vi.stubGlobal('URL', class extends nativeUrl {
      static createObjectURL = vi.fn(() => 'blob:duck');
      static revokeObjectURL = vi.fn();
    });
    profileApiMocks.createProfileMediaUpload.mockReset();
    profileApiMocks.uploadProfileMediaBlob.mockReset();
    profileApiMocks.completeProfileMediaUpload.mockReset();
    cropMocks.renderProfileMediaBlob.mockReset();
    localStorage.clear();
    mockProfileApi();
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('shows avatar and banner edit controls on your own profile', async () => {
    renderProfilePage();

    expect(await screen.findByRole('button', { name: 'Change banner image' })).toBeInTheDocument();
    const avatarButton = screen.getByRole('button', { name: 'Change avatar image' });

    expect(avatarButton).toHaveClass('profile-avatar', 'profile-avatar-editable');
    expect(avatarButton).not.toHaveClass('btn-ghost');
    expect(avatarButton.querySelector('svg')).not.toBeInTheDocument();
    expect(screen.getByLabelText('Choose avatar image')).toBeInTheDocument();
    expect(screen.getByLabelText('Choose banner image')).toBeInTheDocument();
  });

  test('clicking your profile avatar opens the avatar picker', async () => {
    const user = userEvent.setup();

    renderProfilePage();

    const avatarInput = screen.getByLabelText('Choose avatar image') as HTMLInputElement;
    const clickSpy = vi.spyOn(avatarInput, 'click');

    await user.click(await screen.findByRole('button', { name: 'Change avatar image' }));

    expect(clickSpy).toHaveBeenCalledOnce();
  });

  test('uploads a cropped avatar and refreshes the rendered profile image and cached feed', async () => {
    const user = userEvent.setup();
    const queryClient = createTestQueryClient();
    const blob = new Blob(['duck'], { type: 'image/webp' });
    cropMocks.renderProfileMediaBlob.mockResolvedValue(blob);
    profileApiMocks.createProfileMediaUpload.mockResolvedValue({
      objectKey: 'users/user-1/profile/avatar/new-avatar.webp',
      uploadUrl: 'https://upload.quacktrack.test/avatar',
      uploadHeaders: { 'Content-Type': 'image/webp' },
    } satisfies ProfileMediaUploadTarget);
    profileApiMocks.uploadProfileMediaBlob.mockResolvedValue(undefined);
    profileApiMocks.completeProfileMediaUpload.mockResolvedValue({
      id: 'user-1',
      email: 'duck@example.com',
      username: 'duckfan',
      bio: '',
      avatarUrl: 'https://cdn.quacktrack.test/users/user-1/profile/avatar/new-avatar.webp',
      bannerUrl: null,
    });
    queryClient.setQueryData(['feed', 'global', 'infinite'], {
      pages: [
        {
          content: [
            {
              id: 'feed-1',
              feedItemType: 'post',
              actor: { id: 'user-1', username: 'duckfan', avatarUrl: null },
              media: null,
              body: 'hello',
              activityType: null,
              reviewId: null,
              seasonNumber: null,
              episodeNumber: null,
              createdAt: '2026-05-01T00:00:00Z',
              likeCount: 0,
              commentCount: 0,
              likedByViewer: false,
            },
          ],
          page: 0,
          size: 20,
          totalElements: 1,
          totalPages: 1,
          last: true,
        },
      ],
      pageParams: [0],
    });

    renderProfilePage({}, queryClient);

    await screen.findByRole('button', { name: 'Change avatar image' });

    const input = screen.getByLabelText('Choose avatar image') as HTMLInputElement;
    await user.upload(input, new File(['source'], 'avatar.png', { type: 'image/png' }));

    expect(await screen.findByRole('dialog', { name: 'Edit image' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Apply' })).toBeDisabled();
    fireEvent.load(screen.getByAltText('Selected profile avatar preview'));

    await user.click(screen.getByRole('button', { name: 'Apply' }));

    await waitFor(() => {
      expect(profileApiMocks.createProfileMediaUpload).toHaveBeenCalledWith({
        slot: 'avatar',
        contentType: 'image/webp',
        fileSize: 4,
      });
    });

    await waitFor(() => {
      expect(screen.getByAltText('duckfan Avatar')).toHaveAttribute(
        'src',
        'https://cdn.quacktrack.test/users/user-1/profile/avatar/new-avatar.webp',
      );
    });
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Edit image' })).not.toBeInTheDocument();
    });
    expect(queryClient.getQueryData<{ pages: Array<{ content: Array<{ actor: { avatarUrl: string | null } }> }> }>([
      'feed',
      'global',
      'infinite',
    ])?.pages[0].content[0].actor.avatarUrl).toBe(
      'https://cdn.quacktrack.test/users/user-1/profile/avatar/new-avatar.webp',
    );
  });

  test('says when the chosen image cannot be read or cropped', async () => {
    const user = userEvent.setup();
    cropMocks.renderProfileMediaBlob.mockRejectedValue(new Error('Could not export cropped image'));
    renderProfilePage();
    await user.upload(
      await screen.findByLabelText('Choose avatar image'),
      new File(['source'], 'avatar.png', { type: 'image/png' }),
    );
    const preview = await screen.findByAltText('Selected profile avatar preview');

    fireEvent.error(preview);
    expect(screen.getByRole('alert')).toHaveTextContent('This image could not be read.');

    fireEvent.load(preview);
    await user.click(screen.getByRole('button', { name: 'Apply' }));
    expect(await screen.findByText('Could not export cropped image')).toBeInTheDocument();
  });

  test('dragging the crop follows the pointer when the page is zoomed', async () => {
    const user = userEvent.setup();
    renderProfilePage();
    await user.upload(
      await screen.findByLabelText('Choose avatar image'),
      new File(['source'], 'avatar.png', { type: 'image/png' }),
    );
    const preview = await screen.findByAltText('Selected profile avatar preview');
    Object.defineProperties(preview, { naturalWidth: { value: 480 }, naturalHeight: { value: 240 } });
    fireEvent.load(preview);
    const frame = preview.parentElement!;
    frame.setPointerCapture = vi.fn();
    vi.spyOn(frame, 'getBoundingClientRect').mockReturnValue({ height: 300 } as DOMRect);
    expect(preview).toHaveStyle({ left: '-120px' });

    fireEvent.pointerDown(frame, { pointerId: 1, clientX: 100, clientY: 0 });
    fireEvent.pointerMove(frame, { pointerId: 1, clientX: 200, clientY: 0 });

    expect(Number.parseFloat(preview.style.left)).toBeCloseTo(-40);
  });

  test.each([
    ['overview', '/api/users/duckfan/library', 'Could not load this library.'],
    ['stats', '/api/users/duckfan/library', 'Could not load this library.'],
    ['social', '/api/users/duckfan/following', 'Could not load following.'],
    ['collections', '/api/users/duckfan/collections', 'Could not load collections.'],
    ['overview', '/api/users/duckfan', 'Could not load profile stats.'],
  ] as const)('the %s tab reports a failed request to %s', async (tab, pathname, message) => {
    const restore = failRequests(fetchMock, pathname);
    renderProfilePage({ tab });

    expect(await screen.findByText(message)).toBeInTheDocument();
    restore();
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    await waitFor(() => expect(screen.queryByText(message)).not.toBeInTheDocument());
  });

  test.each([
    [404, 'User Not Found'],
    [500, 'Could not load this profile.'],
  ])('another profile answers a %s with "%s"', async (status, message) => {
    failRequests(fetchMock, '/api/users/goosefan', 'GET', status);

    renderProfilePage({ username: 'goosefan' });

    expect(await screen.findByText(message)).toBeInTheDocument();
  });

  test('a failed refresh keeps the loaded profile', async () => {
    const queryClient = createTestQueryClient();
    renderProfilePage({ username: 'goosefan' }, queryClient);
    expect(await screen.findByRole('heading', { name: 'goosefan' })).toBeInTheDocument();
    failRequests(fetchMock, '/api/users/goosefan');

    await queryClient.invalidateQueries({ queryKey: ['user-profile', 'goosefan'] });

    expect(queryClient.getQueryState(['user-profile', 'goosefan'])?.status).toBe('error');
    expect(screen.getByRole('heading', { name: 'goosefan' })).toBeInTheDocument();
  });

  test('empty overviews invite only the owner to browse', async () => {
    mockProfileApi({ library: [showLibraryEntry({ status: 'planning' })] });
    const { unmount } = renderProfilePage();
    expect(await screen.findByText('Nothing in your overview yet')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Browse catalog' })).toBeInTheDocument();
    unmount();

    renderProfilePage({ username: 'goosefan' });
    expect(await screen.findByText('Nothing to show here yet')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Browse catalog' })).not.toBeInTheDocument();
  });

  test('activating a link in your own bio does not open the editor', async () => {
    mockProfileApi({ bio: '[site](https://x.test)' });
    const user = userEvent.setup();
    renderProfilePage();
    const link = await screen.findByRole('link', { name: 'site' });
    link.addEventListener('click', (event) => event.preventDefault());

    await user.click(link);
    expect(fireEvent.keyDown(link, { key: 'Enter' })).toBe(true);
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();

    await user.click(screen.getByTitle('Click to edit bio'));
    expect(screen.getByRole('textbox')).toBeInTheDocument();
  });

  test('activity after the spring clock change lands on its own day', async () => {
    vi.stubEnv('TZ', 'America/New_York');
    vi.useFakeTimers({ now: new Date('2026-04-20T16:00:00Z'), toFake: ['Date'] });
    try {
      const watchedAt = '2026-04-20T14:00:00Z';
      mockProfileApi({ library: [showLibraryEntry({ startedAt: watchedAt, completedAt: watchedAt })] });
      renderProfilePage({ tab: 'stats' });

      expect(await screen.findByTitle(/ 1 event$/)).toHaveAttribute('title', 'Apr 20 · 1 event');
    } finally {
      vi.useRealTimers();
      vi.unstubAllEnvs();
    }
  });

  test('shows following and follower avatar tiles on the social tab', async () => {
    const user = userEvent.setup();

    renderProfilePage({ tab: 'social' });

    const followingTile = await screen.findByTitle('Goose Fan');
    expect(followingTile).toHaveAttribute('href', '/user/Goose%20Fan');

    await user.hover(followingTile);
    expect(await screen.findByText('Goose Fan')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'followers' }));

    const followerTile = await screen.findByTitle('Heron Fan');
    expect(followerTile).toHaveAttribute('href', '/user/Heron%20Fan');
  });

  test('profile following and follower counts link to their social sections', async () => {
    const user = userEvent.setup();

    renderProfilePage({}, undefined, undefined, <LocationProbe />);

    expect(await screen.findByRole('heading', { name: 'duckfan' })).toBeInTheDocument();
    const followingLink = await screen.findByRole('link', { name: '4 following' });
    const followersLink = await screen.findByRole('link', { name: '3 followers' });

    expect(followingLink).toHaveAttribute('href', '/profile/social?section=following');
    expect(followersLink).toHaveAttribute('href', '/profile/social?section=followers');

    await user.click(followersLink);

    expect(screen.getByTestId('current-location')).toHaveTextContent('/profile/social?section=followers');
  });

  test('social tab opens the followers section from the section query param', async () => {
    renderProfilePage({ tab: 'social' }, undefined, ['/profile/social?section=followers']);

    const followerTile = await screen.findByTitle('Heron Fan');
    expect(followerTile).toHaveAttribute('href', '/user/Heron%20Fan');
    expect(screen.getByRole('button', { name: 'followers' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.queryByTitle('Goose Fan')).not.toBeInTheDocument();
  });

  test('shows a profile skeleton instead of the signed-in profile while another profile loads', async () => {
    const user = userEvent.setup();
    const queryClient = createTestQueryClient();

    mockProfileApi({ pendingGooseProfile: true });

    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter>
          <ProfileSwitchHarness />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole('heading', { name: 'duckfan' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Open Goose profile' }));

    expect(screen.getByLabelText('Loading profile')).toBeInTheDocument();
    expect(screen.getByLabelText('Loading profile stats')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'duckfan' })).not.toBeInTheDocument();
    expect(screen.queryByText('Total Shows')).not.toBeInTheDocument();
  });

  test.each([
    ['overview', 'pendingLibrary', 'Loading overview'],
    ['shows', 'pendingCounts', 'Loading profile list'],
    ['social', 'pendingFollowing', 'Loading social list'],
    ['stats', 'pendingLibrary', 'Loading stats'],
    ['reviews', 'pendingReviews', 'Loading reviews'],
    ['collections', 'pendingCollections', 'Loading collections'],
  ] as const)('uses skeletons for the %s loading state', async (tab, pendingOption, label) => {
    mockProfileApi({ [pendingOption]: true });

    renderProfilePage({ tab });

    expect(await screen.findByRole('heading', { name: 'duckfan' })).toBeInTheDocument();
    expect(screen.getByLabelText(label)).toBeInTheDocument();
  });

  test('shows owner role tag beside the profile name', async () => {
    mockProfileApi({ profileRole: 'owner' });

    renderProfilePage();

    const heading = await screen.findByRole('heading', { name: 'duckfan' });
    const header = heading.closest('.profile-header');

    expect(header).not.toBeNull();
    const tag = within(header as HTMLElement).getByLabelText('Owner role');
    expect(tag).toHaveClass('user-role-tag-owner');
    expect(tag.querySelector('.user-role-tag-icon')).toHaveAttribute('aria-hidden', 'true');
    expect(tag.querySelector('.user-role-tag-face')).toBeInTheDocument();
    expect(tag.querySelector('.user-role-tag-crown')).toBeInTheDocument();
    expect(tag.querySelector('.user-role-tag-crown-band')).toBeInTheDocument();
    expect(tag.querySelector('.user-role-tag-crown-gem')).toBeInTheDocument();
  });

  test('shows the critic badge alongside a role tag on the profile', async () => {
    mockProfileApi({ profileRole: 'moderator', profileIsCritic: true });

    renderProfilePage();

    const heading = await screen.findByRole('heading', { name: 'duckfan' });
    const titleRow = within(heading.closest('.profile-title-row') as HTMLElement);
    expect(await titleRow.findByLabelText('Critic badge')).toBeInTheDocument();
    expect(titleRow.getByLabelText('Moderator role')).toBeInTheDocument();
  });

  test('shows saved bio immediately on the profile without refreshing', async () => {
    const user = userEvent.setup();

    renderProfilePage();

    await user.click(await screen.findByRole('button', { name: 'Add a bio' }));
    await user.type(screen.getByPlaceholderText('Tell people a little about yourself...'), 'Still quacking.');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    expect(await screen.findByText('Still quacking.')).toBeInTheDocument();
    expect(screen.queryByPlaceholderText('Tell people a little about yourself...')).not.toBeInTheDocument();
  });

  test('shows a subtle verified checkmark on the profile avatar for verified accounts', async () => {
    mockProfileApi({ profileEmailVerified: true });

    renderProfilePage();

    const heading = await screen.findByRole('heading', { name: 'duckfan' });
    const header = heading.closest('.profile-header');
    const avatar = header?.querySelector('.profile-avatar');

    expect(avatar).not.toBeNull();
    const badge = within(avatar as HTMLElement).getByLabelText('Verified email address');
    expect(badge).not.toHaveTextContent('Verified');
    expect(badge.querySelector('.verified-badge-icon')).toHaveAttribute('aria-hidden', 'true');
  });

  test('positions the verified checkmark as a badge over the avatar edge', () => {
    expect(indexCss).toMatch(/\.profile-avatar\s*\{[^}]*overflow:\s*visible;/);
    expect(indexCss).toMatch(
      /\.verified-badge\s*\{[^}]*position:\s*absolute;[^}]*right:\s*-8px;[^}]*bottom:\s*-6px;[^}]*width:\s*42px;[^}]*height:\s*42px;[^}]*clip-path:\s*var\(--verified-badge-shape\);/,
    );
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.verified-badge\s*\{[^}]*right:\s*-6px;[^}]*bottom:\s*-4px;[^}]*width:\s*36px;[^}]*height:\s*36px;/,
    );
  });

  test('keeps the overlapped profile name readable in light mode without layout changes', () => {
    expect(indexCss).toMatch(
      /\[data-theme='light'\]\s+\.profile-title-row h1\s*\{[^}]*color:\s*#fff;[^}]*text-shadow:/,
    );
  });

  test('shows the follow button on another user profile', async () => {
    renderProfilePage({ username: 'goosefan' });

    expect(await screen.findByRole('button', { name: 'Follow' })).toBeInTheDocument();
  });

  test('hides follow and report actions from signed-out visitors on another user profile', async () => {
    mockProfileApi({ authenticated: false });

    renderProfilePage({ username: 'goosefan' });

    expect(await screen.findByRole('heading', { name: 'goosefan' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Follow' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Report' })).not.toBeInTheDocument();
  });

  test('profile collections tab renders folder cards with collection links', async () => {
    renderProfilePage({ tab: 'collections' });

    const folder = await screen.findByRole('link', { name: /Halloween/i });

    expect(folder).toHaveAttribute('href', '/user/duckfan/collection/halloween');
    expect(screen.getByText('3 titles')).toBeInTheDocument();
  });

  test('shows all profile favorites split into show and movie sections', async () => {
    mockProfileApi({
      library: [
        ...Array.from({ length: 7 }, (_, index) =>
          favoriteLibraryEntry('tv', 200 + index, `Show Favorite ${index + 1}`),
        ),
        ...Array.from({ length: 7 }, (_, index) =>
          favoriteLibraryEntry('movie', 100 + index, `Movie Favorite ${index + 1}`),
        ),
      ],
    });

    renderProfilePage();

    const showsHeading = await screen.findByRole('heading', { name: 'Favorite Shows' });
    const moviesHeading = await screen.findByRole('heading', { name: 'Favorite Movies' });
    const showsSection = showsHeading.closest('section') as HTMLElement;
    const moviesSection = moviesHeading.closest('section') as HTMLElement;

    expect(within(showsSection).getByText('Show Favorite 1')).toBeInTheDocument();
    expect(within(showsSection).getByText('Show Favorite 7')).toBeInTheDocument();
    expect(within(showsSection).queryByText('Movie Favorite 1')).not.toBeInTheDocument();
    expect(within(moviesSection).getByText('Movie Favorite 1')).toBeInTheDocument();
    expect(within(moviesSection).getByText('Movie Favorite 7')).toBeInTheDocument();
    expect(within(moviesSection).queryByText('Show Favorite 1')).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Favorites' })).not.toBeInTheDocument();
  });

  test('owners can open the collection create form from their profile', async () => {
    const user = userEvent.setup();

    renderProfilePage({ tab: 'collections' });

    await user.click(await screen.findByRole('button', { name: 'New collection' }));

    expect(screen.getByLabelText('Collection name')).toBeInTheDocument();
    expect(screen.getByLabelText('Description (Optional)')).toBeInTheDocument();
  });

  test('shows season start and finish dates in the expanded shows list view', async () => {
    const user = userEvent.setup();
    mockProfileApi({
      library: [
        showLibraryEntry({
          status: 'completed',
          completedAt: '2026-01-18T22:05:00Z',
          watchedEpisodeCount: 8,
          seasons: [
            {
              seasonNumber: 1,
              status: 'completed',
              score: null,
              completed: true,
              watchedEpisodeCount: 8,
              totalEpisodeCount: 8,
              rewatches: 0,
              startedAt: '2026-01-04T10:15:30Z',
              completedAt: '2026-01-18T22:05:00Z',
            },
            {
              seasonNumber: 2,
              status: 'watching',
              score: null,
              completed: false,
              watchedEpisodeCount: 2,
              totalEpisodeCount: 8,
              rewatches: 0,
              startedAt: '2026-02-01T09:00:00Z',
              completedAt: '2026-02-10T09:00:00Z',
            },
          ],
        }),
      ],
    });

    renderProfilePage({ tab: 'shows' });

    await user.click(await screen.findByRole('button', { name: 'List view' }));
    await user.click(await screen.findByText('8/16'));

    expect(await screen.findByText('Started')).toBeInTheDocument();
    expect(screen.getByText('Finished')).toBeInTheDocument();
    expect(screen.getByText(formatTestDate('2026-01-04T10:15:30Z'))).toBeInTheDocument();
    expect(screen.getByText(formatTestDate('2026-01-18T22:05:00Z'))).toBeInTheDocument();
    expect(screen.getByText(formatTestDate('2026-02-01T09:00:00Z'))).toBeInTheDocument();
    expect(screen.queryByText(formatTestDate('2026-02-10T09:00:00Z'))).not.toBeInTheDocument();
  });

  test('shows completed season ratio on overview poster grids', async () => {
    mockProfileApi({
      library: [partiallyCompletedWatchingShow()],
    });

    renderProfilePage();

    expect(await screen.findByText('Currently watching')).toBeInTheDocument();
    expect(screen.getByText('1/4 seasons')).toBeInTheDocument();
  });

  test('hides the season ratio when the season total is unknown', async () => {
    mockProfileApi({
      library: [{ ...partiallyCompletedWatchingShow(), seasonCount: null, airedSeasonCount: null }],
    });

    renderProfilePage();

    expect(await screen.findByText('Currently watching')).toBeInTheDocument();
    expect(screen.queryByText(/\d\/\d seasons?/)).not.toBeInTheDocument();
  });

  test('shows completed season ratio on shows grid cards only', async () => {
    const user = userEvent.setup();
    mockProfileApi({
      library: [partiallyCompletedWatchingShow()],
    });

    renderProfilePage({ tab: 'shows' });

    expect(await screen.findByText('1/4 seasons')).toBeInTheDocument();

    await user.click(await screen.findByRole('button', { name: 'List view' }));

    expect(screen.queryByText('1/4 seasons')).not.toBeInTheDocument();
  });

  test('shows watched date for completed movies in list view', async () => {
    const user = userEvent.setup();
    mockProfileApi({
      library: [movieLibraryEntry({ rewatches: 2 })],
    });

    renderProfilePage({ tab: 'movies' });

    await user.click(await screen.findByRole('button', { name: 'List view' }));

    expect(await screen.findByText('Watched at')).toBeInTheDocument();
    expect(screen.getByText(formatTestDate('2026-01-18T22:05:00Z'))).toBeInTheDocument();
    expect(screen.getByText('2 rewatches')).toBeInTheDocument();
  });

  test('sorts show groups by release date in either direction while keeping status sections', async () => {
    const user = userEvent.setup();
    mockProfileApi({
      library: [
        showLibraryEntry({
          tmdbId: 301,
          title: 'Older Harbor',
          releaseYear: 2025,
          releaseDate: '2025-01-03',
          lastInteractedAt: '2026-04-27T12:00:00Z',
        }),
        showLibraryEntry({
          tmdbId: 302,
          title: 'Newer Harbor',
          releaseYear: 2025,
          releaseDate: '2025-11-19',
          lastInteractedAt: '2026-03-27T12:00:00Z',
        }),
      ],
    });

    renderProfilePage({ tab: 'shows' });

    expect(await screen.findByText('Older Harbor')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Sort profile list' }));
    await user.click(screen.getByRole('radio', { name: 'Release Date' }));

    let watchingSection = sectionForHeading(/watching/i);
    expect(watchingSection).not.toBeNull();
    expectTitleOrder(watchingSection as HTMLElement, ['Newer Harbor', 'Older Harbor']);
    expect(screen.getByRole('heading', { name: /watching/i })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sort profile list' }).querySelector('.profile-list-sort-dot')).toBeInTheDocument();

    await user.click(screen.getByRole('radio', { name: 'Ascending' }));

    watchingSection = sectionForHeading(/watching/i);
    expectTitleOrder(watchingSection as HTMLElement, ['Older Harbor', 'Newer Harbor']);
  });

  test.each([
    ['release', 'Release Date'],
    ['watched', 'Watched Date'],
    ['rating', 'Rating'],
  ])('requests %s sorted library pages in either direction', async (sort, label) => {
    const user = userEvent.setup();
    mockProfileApi({ library: [showLibraryEntry()] });

    renderProfilePage({ tab: 'shows' });

    await screen.findByText('Northwind');
    await user.click(screen.getByRole('button', { name: 'Sort profile list' }));
    await user.click(screen.getByRole('radio', { name: label }));

    const sortedPage = `/api/users/duckfan/library/page?mediaType=tv&status=watching&page=0&size=50&sort=${sort}`;
    await waitFor(() => expect(requestUrls()).toContain(`${sortedPage}&direction=desc`));

    await user.click(screen.getByRole('radio', { name: 'Ascending' }));

    await waitFor(() => expect(requestUrls()).toContain(`${sortedPage}&direction=asc`));
  });

  test('shows tab requests status counts and first status pages with size 50', async () => {
    mockProfileApi({
      library: [
        showLibraryEntry({ tmdbId: 701, title: 'Watching Page Seed', status: 'watching' }),
        showLibraryEntry({ tmdbId: 702, title: 'Completed Page Seed', status: 'completed' }),
        showLibraryEntry({ tmdbId: 703, title: 'Planning Page Seed', status: 'planning' }),
      ],
    });

    renderProfilePage({ tab: 'shows' });

    expect(await screen.findByText('Watching Page Seed')).toBeInTheDocument();
    await waitFor(() => {
      expect(requestUrls()).toContain('/api/users/duckfan/library/counts?mediaType=tv');
      expect(requestUrls()).toContain(
        '/api/users/duckfan/library/page?mediaType=tv&status=watching&page=0&size=50&sort=default&direction=desc',
      );
      expect(requestUrls()).toContain(
        '/api/users/duckfan/library/page?mediaType=tv&status=completed&page=0&size=50&sort=default&direction=desc',
      );
      expect(requestUrls()).toContain(
        '/api/users/duckfan/library/page?mediaType=tv&status=planning&page=0&size=50&sort=default&direction=desc',
      );
    });
  });

  test('sort changes request server sorted page zero and reset visible status results', async () => {
    const user = userEvent.setup();
    mockProfileApi({
      library: [
        showLibraryEntry({
          tmdbId: 901,
          title: 'Older Release Server Page',
          releaseDate: '2020-01-01',
          lastInteractedAt: '2026-05-01T00:00:00Z',
        }),
        showLibraryEntry({
          tmdbId: 902,
          title: 'Newer Release Server Page',
          releaseDate: '2026-01-01',
          lastInteractedAt: '2026-04-01T00:00:00Z',
        }),
      ],
    });

    renderProfilePage({ tab: 'shows' });

    expect(await screen.findByText('Older Release Server Page')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Sort profile list' }));
    await user.click(screen.getByRole('radio', { name: 'Release Date' }));

    await waitFor(() => {
      expect(requestUrls()).toContain(
        '/api/users/duckfan/library/page?mediaType=tv&status=watching&page=0&size=50&sort=release&direction=desc',
      );
    });
    expectTitleOrder(sectionForHeading(/watching/i) as HTMLElement, [
      'Newer Release Server Page',
      'Older Release Server Page',
    ]);
  });

  test('load more paginates each status independently', async () => {
    const user = userEvent.setup();
    mockProfileApi({
      library: [
        ...Array.from({ length: 51 }, (_, index) =>
          showLibraryEntry({
            tmdbId: 1000 + index,
            title: `Watching Independent ${index + 1}`,
            status: 'watching',
            lastInteractedAt: new Date(Date.UTC(2026, 0, 1, 0, 0, 51 - index)).toISOString(),
          }),
        ),
        ...Array.from({ length: 51 }, (_, index) =>
          showLibraryEntry({
            tmdbId: 1100 + index,
            title: `Completed Independent ${index + 1}`,
            status: 'completed',
            lastInteractedAt: new Date(Date.UTC(2026, 0, 2, 0, 0, 51 - index)).toISOString(),
          }),
        ),
      ],
    });

    renderProfilePage({ tab: 'shows' });

    expect(await screen.findByText('Watching Independent 1')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Load more completed' }));

    expect(await screen.findByText('Completed Independent 51')).toBeInTheDocument();
    expect(screen.queryByText('Watching Independent 51')).not.toBeInTheDocument();
    expect(requestUrls()).toContain(
      '/api/users/duckfan/library/page?mediaType=tv&status=completed&page=1&size=50&sort=default&direction=desc',
    );
    expect(requestUrls()).not.toContain(
      '/api/users/duckfan/library/page?mediaType=tv&status=watching&page=1&size=50&sort=default&direction=desc',
    );
  });

  test('closes the profile list sort menu with Escape and outside clicks', async () => {
    const user = userEvent.setup();
    mockProfileApi({
      library: [showLibraryEntry()],
    });

    renderProfilePage({ tab: 'shows' });

    await screen.findByText('Northwind');
    await user.click(screen.getByRole('button', { name: 'Sort profile list' }));
    expect(screen.getByRole('group', { name: 'Profile list sorting' })).toBeInTheDocument();

    await user.keyboard('{Escape}');
    expect(screen.queryByRole('group', { name: 'Profile list sorting' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Sort profile list' }));
    expect(screen.getByRole('group', { name: 'Profile list sorting' })).toBeInTheDocument();

    await user.click(document.body);
    expect(screen.queryByRole('group', { name: 'Profile list sorting' })).not.toBeInTheDocument();
  });

  test('persists own profile sorting per tab and clears storage after returning to default descending', async () => {
    const user = userEvent.setup();
    mockProfileApi({
      library: [
        showLibraryEntry({ tmdbId: 601, title: 'Older Show', releaseYear: 2017 }),
        showLibraryEntry({ tmdbId: 602, title: 'Newer Show', releaseYear: 2024 }),
        movieLibraryEntry({ tmdbId: 603, title: 'Older Movie', releaseYear: 2016 }),
        movieLibraryEntry({ tmdbId: 604, title: 'Newer Movie', releaseYear: 2025 }),
      ],
    });

    const firstRender = renderProfilePage({ tab: 'shows' });

    await screen.findByText('Older Show');
    await user.click(screen.getByRole('button', { name: 'Sort profile list' }));
    await user.click(screen.getByRole('radio', { name: 'Release Date' }));
    await user.click(screen.getByRole('radio', { name: 'Ascending' }));

    expect(localStorage.getItem('qt-profile-list-sort:user-1:shows')).toContain('"release"');
    expect(localStorage.getItem('qt-profile-list-sort:user-1:movies')).toBeNull();
    expectTitleOrder(sectionForHeading(/watching/i) as HTMLElement, ['Older Show', 'Newer Show']);

    firstRender.unmount();
    renderProfilePage({ tab: 'shows' });

    await screen.findByText('Older Show');
    expectTitleOrder(sectionForHeading(/watching/i) as HTMLElement, ['Older Show', 'Newer Show']);

    await user.click(screen.getByRole('button', { name: 'Sort profile list' }));
    await user.click(screen.getByRole('radio', { name: 'Default' }));
    await user.click(screen.getByRole('radio', { name: 'Descending' }));

    expect(localStorage.getItem('qt-profile-list-sort:user-1:shows')).toBeNull();
    expect(screen.getByRole('button', { name: 'Sort profile list' }).querySelector('.profile-list-sort-dot')).not.toBeInTheDocument();
  });

  test('does not persist viewed profile sorting after remounting that profile', async () => {
    const user = userEvent.setup();
    mockProfileApi({
      gooseLibrary: [
        showLibraryEntry({
          tmdbId: 701,
          title: 'Goose Older Show',
          releaseYear: 2019,
          lastInteractedAt: '2026-05-01T00:00:00Z',
        }),
        showLibraryEntry({
          tmdbId: 702,
          title: 'Goose Newer Show',
          releaseYear: 2025,
          lastInteractedAt: '2026-04-01T00:00:00Z',
        }),
      ],
    });

    const firstRender = renderProfilePage({ username: 'goosefan', tab: 'shows' });

    await screen.findByText('Goose Older Show');
    await user.click(screen.getByRole('button', { name: 'Sort profile list' }));
    await user.click(screen.getByRole('radio', { name: 'Release Date' }));

    expectTitleOrder(sectionForHeading(/watching/i) as HTMLElement, ['Goose Newer Show', 'Goose Older Show']);
    expect(localStorage.getItem('qt-profile-list-sort:user-2:shows')).toBeNull();

    firstRender.unmount();
    renderProfilePage({ username: 'goosefan', tab: 'shows' });

    await screen.findByText('Goose Older Show');
    expectTitleOrder(sectionForHeading(/watching/i) as HTMLElement, ['Goose Older Show', 'Goose Newer Show']);
  });

  test.each(['poster', 'list'])('quick actions on a specials entry leave the main show alone in %s view', async (view) => {
    const user = userEvent.setup();
    mockProfileApi({
      library: [
        showLibraryEntry({ tmdbId: 303, title: 'Sky Harbor: Specials', mediaVariant: 'specials', status: 'planning' }),
      ],
    });
    renderProfilePage({ tab: 'shows' });

    if (view === 'list') {
      await user.click(await screen.findByRole('button', { name: 'List view' }));
    } else {
      await user.hover(await screen.findByText('Sky Harbor: Specials'));
    }
    await user.click(await screen.findByRole('button', { name: 'Remove Sky Harbor: Specials from planning' }));

    const libraryCalls = () =>
      fetchMock.mock.calls
        .map(([input]) => requestUrl(input))
        .filter((url) => url.pathname.startsWith('/api/library/tv/303'));
    await waitFor(() => expect(libraryCalls()).not.toHaveLength(0));
    expect(libraryCalls().map((url) => url.searchParams.get('variant'))).toEqual(libraryCalls().map(() => 'specials'));
  });

  test('removes planning shows from your shows list', async () => {
    const user = userEvent.setup();
    mockProfileApi({
      library: [
        showLibraryEntry({
          tmdbId: 303,
          title: 'Sky Harbor',
          status: 'planning',
          startedAt: null,
          watchedEpisodeCount: 0,
        }),
      ],
    });

    renderProfilePage({ tab: 'shows' });

    await user.click(await screen.findByRole('button', { name: 'List view' }));
    await user.click(await screen.findByRole('button', { name: 'Remove Sky Harbor from planning' }));

    await waitFor(() => expect(wasRequested('DELETE', '/api/library/tv/303')).toBe(true));
    await waitFor(() => {
      expect(screen.queryByText('Sky Harbor')).not.toBeInTheDocument();
    });
  });

  test('shows profile overview next-episode action on touch devices without hover', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('matchMedia', createMatchMedia(true));
    mockProfileApi({
      library: [showLibraryEntry()],
      nextEpisode: { seasonNumber: 1, episodeNumber: 4 },
    });

    renderProfilePage();

    expect(await screen.findByText('Currently watching')).toBeInTheDocument();
    const markNextButton = await screen.findByRole('button', { name: 'Mark next episode' });
    await waitFor(() => expect(markNextButton).not.toBeDisabled());
    await user.click(markNextButton);

    await waitFor(() => expect(wasRequested('POST', '/api/library/tv/202/mark-next-episode')).toBe(true));
  });

  test('disables the next-episode action on a show with nothing to mark', async () => {
    vi.stubGlobal('matchMedia', createMatchMedia(true));
    mockProfileApi({ library: [showLibraryEntry({ status: 'planning' })], canAdvance: false });

    renderProfilePage({ tab: 'shows' });

    expect(await screen.findByTitle('No new episodes aired yet')).toBeDisabled();
  });

  test('shows profile movie grid completion action on touch devices without hover', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('matchMedia', createMatchMedia(true));
    mockProfileApi({
      library: [
        movieLibraryEntry({ status: 'planning', score: null, startedAt: null, completedAt: null }),
      ],
    });

    renderProfilePage({ tab: 'movies' });

    expect(await screen.findByText('The Quiet Hour')).toBeInTheDocument();
    const markCompletedButton = await screen.findByRole('button', { name: 'Mark completed' });
    expect(markCompletedButton.closest('a')).not.toHaveTextContent('Planning');
    expect(markCompletedButton).toHaveStyle({ width: '34px', height: '34px' });
    await waitFor(() => expect(markCompletedButton).not.toBeDisabled());
    await user.click(markCompletedButton);

    await waitFor(() => expect(wasRequested('PUT', '/api/library/movie/101', '"status":"completed"')).toBe(true));
  });

  test('touch planning posters hide progress text and use larger poster actions', async () => {
    vi.stubGlobal('matchMedia', createMatchMedia(true));
    mockProfileApi({
      library: [showLibraryEntry({ status: 'planning', startedAt: null, watchedEpisodeCount: 0 })],
    });

    renderProfilePage({ tab: 'shows' });

    expect(await screen.findByText('Northwind')).toBeInTheDocument();
    const markNextButton = await screen.findByRole('button', { name: 'Mark next episode' });
    const posterLink = markNextButton.closest('a');

    expect(posterLink).not.toHaveTextContent('Not started');
    expect(markNextButton).toHaveStyle({ width: '34px', height: '34px' });
    expect(
      within(posterLink as HTMLElement).getByRole('button', {
        name: 'Remove Northwind from planning',
      }),
    ).toHaveStyle({ width: '34px', height: '34px' });
  });

  test('phone show list hides status counts and only offers grid view', async () => {
    vi.stubGlobal('matchMedia', createMatchMedia(true));
    mockProfileApi({
      library: [showLibraryEntry()],
    });

    renderProfilePage({ tab: 'shows' });

    expect(await screen.findByText('Northwind')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'List view' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'All' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Watching' })).toBeInTheDocument();
  });

  test('lets shows, movies, and title pages scroll as one document without pinned sidebars', () => {
    const profileSideNavRule = indexCss.match(/\.profile-side-nav\s*\{([\s\S]*?)\n\}/)?.[1] ?? '';
    const mediaSidebarRule = indexCss.match(/\.media-sidebar\s*\{([\s\S]*?)\n\}/)?.[1] ?? '';

    expect(profileSideNavRule).not.toMatch(/position:\s*sticky;/);
    expect(mediaSidebarRule).not.toMatch(/position:\s*sticky;/);
  });

  test('overview omits stats charts while keeping library sections', async () => {
    mockProfileApi({
      library: [{ ...showWithSeasonAndTitleRatings(), genres: ['Drama'] }],
    });

    renderProfilePage();

    expect(await screen.findByText('Currently watching')).toBeInTheDocument();
    expect(screen.getByText('Northwind')).toBeInTheDocument();
    expect(screen.getByText('Northwind').closest('.poster-grid')).toHaveClass('poster-grid-compact');
    expect(screen.queryByText('Genres watched')).not.toBeInTheDocument();
    expect(screen.queryByText('Score distribution')).not.toBeInTheDocument();
  });

  test('stats score distribution counts whole-title ratings and shows hover count', async () => {
    const user = userEvent.setup();
    mockProfileApi({
      library: [showWithSeasonAndTitleRatings()],
    });

    renderProfilePage({ tab: 'stats' });

    expect(await screen.findByText('Score distribution')).toBeInTheDocument();
    const ratedBucket = await screen.findByLabelText('Score 8: 1 rating');
    expect(ratedBucket.parentElement).toHaveStyle({ height: '100%' });
    expect(ratedBucket).toHaveStyle({ height: '100%' });
    expect(screen.getByLabelText('Score 9: 0 ratings')).toHaveStyle({ height: '0%' });

    expect(screen.queryByText('1 rating')).not.toBeInTheDocument();
    await user.hover(ratedBucket);
    expect(await screen.findByText('1 rating')).toHaveStyle({ top: '0px' });
    expect(screen.queryByText('Rate titles to see your score distribution.')).not.toBeInTheDocument();
  });
});

function renderProfilePage(
  props: Partial<ComponentProps<typeof ProfilePage>> = {},
  queryClient = createTestQueryClient(),
  initialEntries = ['/profile'],
  children: ReactNode = null,
) {
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={initialEntries}>
        <ProfilePage onNav={() => {}} {...props} />
        {children}
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function LocationProbe() {
  const location = useLocation();
  return <output data-testid="current-location">{`${location.pathname}${location.search}`}</output>;
}

function ProfileSwitchHarness() {
  const [username, setUsername] = useState<string | undefined>(undefined);

  return (
    <>
      <button type="button" onClick={() => setUsername('goosefan')}>
        Open Goose profile
      </button>
      <ProfilePage onNav={() => {}} username={username} />
    </>
  );
}

const emptyStats = {
  totalShows: 0,
  totalMovies: 0,
  episodesWatched: 0,
  meanScore: null,
  daysWatched: 0,
  watchingCount: 0,
  completedCount: 0,
  planningCount: 0,
  pausedCount: 0,
  droppedCount: 0,
  reviewsWritten: 0,
};

function mockProfileApi(options: {
  authenticated?: boolean;
  library?: unknown[];
  gooseLibrary?: unknown[];
  nextEpisode?: { seasonNumber: number; episodeNumber: number } | null;
  canAdvance?: boolean;
  profileRole?: 'user' | 'moderator' | 'admin' | 'owner';
  profileEmailVerified?: boolean;
  profileIsCritic?: boolean;
  pendingGooseProfile?: boolean;
  pendingLibrary?: boolean;
  pendingCounts?: boolean;
  pendingFollowing?: boolean;
  pendingCollections?: boolean;
  pendingReviews?: boolean;
  bio?: string;
} = {}) {
  let library = [...(options.library ?? [])];
  const gooseLibrary = [...(options.gooseLibrary ?? [])];
  let selfBio = options.bio ?? '';

  fetchMock.mockImplementation(async (input, init) => {
    const url = requestUrl(input);
    const requestMethod =
      init?.method ??
      (typeof input === 'object' && input !== null && 'method' in input ? input.method : 'GET');

    if (url.pathname === '/api/auth/me') {
      if (options.authenticated === false) {
        return jsonResponse({ message: 'Unauthorized' }, 401);
      }
      if (requestMethod === 'PATCH') {
        const body = JSON.parse(String(init?.body ?? '{}')) as { bio?: string };
        selfBio = body.bio ?? selfBio;
      }
      return jsonResponse({
        id: 'user-1',
        email: 'duck@example.com',
        username: 'duckfan',
        bio: selfBio,
        role: options.profileRole ?? 'user',
        isCritic: options.profileIsCritic ?? false,
        avatarUrl: null,
        bannerUrl: null,
        emailVerified: options.profileEmailVerified ?? false,
      });
    }

    if (url.pathname === '/api/users/duckfan') {
      return jsonResponse({
        id: 'user-1',
        username: 'duckfan',
        bio: selfBio,
        role: options.profileRole ?? 'user',
        isCritic: options.profileIsCritic ?? false,
        avatarUrl: null,
        bannerUrl: null,
        emailVerified: options.profileEmailVerified ?? false,
        createdAt: '2026-04-01T00:00:00Z',
        followersCount: 3,
        followingCount: 4,
        isFollowing: false,
        isSelf: true,
        stats: emptyStats,
        visibility: 'public',
      });
    }

    if (url.pathname === '/api/users/goosefan') {
      if (options.pendingGooseProfile) {
        return new Promise<Response>(() => {});
      }
      return jsonResponse({
        id: 'user-2',
        username: 'goosefan',
        bio: 'Watching everything.',
        role: 'user',
        avatarUrl: null,
        bannerUrl: null,
        emailVerified: false,
        createdAt: '2026-04-02T00:00:00Z',
        followersCount: 1,
        followingCount: 2,
        isFollowing: false,
        isSelf: false,
        stats: emptyStats,
        visibility: 'public',
      });
    }

    if (url.pathname === '/api/users/duckfan/library/counts') {
      if (options.pendingCounts) {
        return new Promise<Response>(() => {});
      }
      return jsonResponse(libraryStatusCounts(library, url.searchParams.get('mediaType')));
    }

    if (url.pathname === '/api/users/duckfan/library/page') {
      return jsonResponse(pagedLibrary(library, url));
    }

    if (url.pathname === '/api/users/duckfan/library') {
      if (options.pendingLibrary) {
        return new Promise<Response>(() => {});
      }
      return jsonResponse(library);
    }

    if (url.pathname === '/api/users/duckfan/collections') {
      if (options.pendingCollections) {
        return new Promise<Response>(() => {});
      }
      return jsonResponse([
        {
          id: 'collection-1',
          name: 'Halloween',
          slug: 'halloween',
          description: 'October watches.',
          itemCount: 3,
          previewItems: [
            {
              mediaType: 'movie',
              tmdbId: 101,
              title: 'The Quiet Hour',
              releaseYear: 2024,
              posterPath: '/quiet.jpg',
              backdropPath: null,
            },
            {
              mediaType: 'tv',
              tmdbId: 202,
              title: 'Northwind',
              releaseYear: 2025,
              posterPath: '/northwind.jpg',
              backdropPath: null,
            },
          ],
          createdAt: '2026-05-01T00:00:00Z',
          updatedAt: '2026-05-01T00:00:00Z',
          ownedByViewer: true,
          containsRequestedMedia: null,
          visibility: 'public',
        },
      ]);
    }

    if (url.pathname === '/api/users/goosefan/library/counts') {
      return jsonResponse(libraryStatusCounts(gooseLibrary, url.searchParams.get('mediaType')));
    }

    if (url.pathname === '/api/users/goosefan/library/page') {
      return jsonResponse(pagedLibrary(gooseLibrary, url));
    }

    if (url.pathname === '/api/users/goosefan/library') {
      return jsonResponse(gooseLibrary);
    }

    if (url.pathname === '/api/users/duckfan/following') {
      if (options.pendingFollowing) {
        return new Promise<Response>(() => {});
      }
      return jsonResponse([
        {
          id: 'user-2',
          username: 'Goose Fan',
          avatarUrl: 'https://cdn.quacktrack.test/goose.webp',
        },
      ]);
    }

    if (url.pathname === '/api/users/duckfan/followers') {
      return jsonResponse([
        {
          id: 'user-3',
          username: 'Heron Fan',
          avatarUrl: null,
        },
      ]);
    }

    if (url.pathname === '/api/users/duckfan/reviews') {
      if (options.pendingReviews) {
        return new Promise<Response>(() => {});
      }
      return jsonResponse({
        content: [],
        page: 0,
        size: 20,
        totalElements: 0,
        totalPages: 0,
        last: true,
      });
    }

    if (url.pathname === '/api/library/tv/202/next-episode') {
      return jsonResponse({
        canAdvance: options.canAdvance ?? true,
        lastWatched: options.nextEpisode ?? null,
      });
    }

    if (url.pathname === '/api/library/movie/101/next-episode') {
      return jsonResponse({
        canAdvance: true,
        lastWatched: null,
      });
    }

    if (url.pathname === '/api/library/tv/202/mark-next-episode' && requestMethod === 'POST') {
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        seasonNumber: options.nextEpisode?.seasonNumber ?? 1,
        episodeNumber: options.nextEpisode?.episodeNumber ?? 1,
        watched: true,
      });
    }

    const putLibraryMatch = url.pathname.match(/^\/api\/library\/([^/]+)\/(\d+)$/);
    if (putLibraryMatch && requestMethod === 'PUT') {
      const [, mediaType, tmdbIdRaw] = putLibraryMatch;
      const tmdbId = Number(tmdbIdRaw);
      const body = JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
      library = library.map((entry) => {
        const item = entry as { mediaType?: string; tmdbId?: number };
        return item.mediaType === mediaType && item.tmdbId === tmdbId
          ? { ...(entry as object), ...body }
          : entry;
      });
      const updated = library.find((entry) => {
        const item = entry as { mediaType?: string; tmdbId?: number };
        return item.mediaType === mediaType && item.tmdbId === tmdbId;
      });
      return jsonResponse(updated ?? { mediaType, tmdbId, ...body });
    }

    const deleteLibraryMatch = url.pathname.match(/^\/api\/library\/([^/]+)\/(\d+)$/);
    if (deleteLibraryMatch && requestMethod === 'DELETE') {
      const [, mediaType, tmdbIdRaw] = deleteLibraryMatch;
      const tmdbId = Number(tmdbIdRaw);
      library = library.filter((entry) => {
        const item = entry as { mediaType?: string; tmdbId?: number };
        return item.mediaType !== mediaType || item.tmdbId !== tmdbId;
      });
      return emptyResponse();
    }

    throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
  });
}

type TestLibraryStatus = 'watching' | 'completed' | 'planning' | 'paused' | 'dropped';

interface TestLibraryEntry {
  mediaType?: string;
  tmdbId?: number;
  status?: TestLibraryStatus;
  title?: string;
  releaseDate?: string | null;
  releaseYear?: number | null;
  lastInteractedAt?: string | null;
}

function wasRequested(method: string, pathname: string, bodyPart = '') {
  return fetchMock.mock.calls.some(
    ([input, init]) =>
      requestUrl(input).pathname === pathname && init?.method === method && String(init.body).includes(bodyPart),
  );
}

function requestUrls() {
  return fetchMock.mock.calls.map(([input]) => {
    const url = requestUrl(input);
    return `${url.pathname}${url.search}`;
  });
}

function libraryStatusCounts(entries: unknown[], mediaType: string | null) {
  const counts: Record<TestLibraryStatus | 'all', number> = {
    all: 0,
    watching: 0,
    completed: 0,
    planning: 0,
    paused: 0,
    dropped: 0,
  };
  for (const entry of entries.map(asTestLibraryEntry)) {
    if (entry.mediaType !== mediaType || !entry.status) continue;
    counts[entry.status] += 1;
    counts.all += 1;
  }
  return counts;
}

function pagedLibrary(entries: unknown[], url: URL) {
  const mediaType = url.searchParams.get('mediaType');
  const status = url.searchParams.get('status') as TestLibraryStatus | null;
  const page = Math.max(0, Number.parseInt(url.searchParams.get('page') ?? '0', 10) || 0);
  const size = Math.min(50, Math.max(1, Number.parseInt(url.searchParams.get('size') ?? '50', 10) || 50));
  const sort = url.searchParams.get('sort') ?? 'default';
  const direction = url.searchParams.get('direction') === 'asc' ? 'asc' : 'desc';
  const filtered = entries
    .map(asTestLibraryEntry)
    .filter((entry) => entry.mediaType === mediaType && entry.status === status);
  const sorted = sortTestLibraryEntries(filtered, sort, direction);
  const start = page * size;
  const totalPages = filtered.length === 0 ? 0 : Math.ceil(filtered.length / size);
  return {
    content: sorted.slice(start, start + size),
    page,
    size,
    totalElements: filtered.length,
    totalPages,
    last: page + 1 >= totalPages,
  };
}

function asTestLibraryEntry(entry: unknown): TestLibraryEntry {
  return entry as TestLibraryEntry;
}

function sortTestLibraryEntries(
  entries: TestLibraryEntry[],
  sort: string,
  direction: 'asc' | 'desc',
) {
  const sortValue = (entry: TestLibraryEntry) =>
    (sort === 'release' ? (entry.releaseDate ?? String(entry.releaseYear)) : entry.lastInteractedAt) ?? '';
  return [...entries].sort((left, right) => {
    const ascending = sortValue(left).localeCompare(sortValue(right));
    return direction === 'asc' ? ascending : -ascending;
  });
}

function showWithSeasonAndTitleRatings() {
  return showLibraryEntry({
    score: 8,
    watchedEpisodeCount: 8,
    rewatches: 1,
    seasons: [
      {
        seasonNumber: 1,
        status: 'completed',
        score: 9,
        completed: true,
        watchedEpisodeCount: 8,
        totalEpisodeCount: 8,
        rewatches: 0,
        startedAt: '2026-01-04T10:15:30Z',
        completedAt: '2026-01-18T22:05:00Z',
      },
    ],
  });
}

function partiallyCompletedWatchingShow() {
  return showLibraryEntry({
    seasonCount: 9,
    airedSeasonCount: 4,
    watchedEpisodeCount: 10,
    hasUnwatchedAiredEpisode: true,
    seasons: [
      {
        seasonNumber: 0,
        status: 'completed',
        score: null,
        completed: true,
        watchedEpisodeCount: 1,
        totalEpisodeCount: 1,
        rewatches: 0,
        startedAt: '2026-01-03T10:15:30Z',
        completedAt: '2026-01-03T11:15:30Z',
      },
      {
        seasonNumber: 1,
        status: 'completed',
        score: null,
        completed: true,
        watchedEpisodeCount: 8,
        totalEpisodeCount: 8,
        rewatches: 0,
        startedAt: '2026-01-04T10:15:30Z',
        completedAt: '2026-01-18T22:05:00Z',
      },
      {
        seasonNumber: 2,
        status: 'watching',
        score: null,
        completed: false,
        watchedEpisodeCount: 2,
        totalEpisodeCount: 8,
        rewatches: 0,
        startedAt: '2026-02-01T09:00:00Z',
        completedAt: null,
      },
    ],
  });
}

function sectionForHeading(name: RegExp) {
  return screen.getByRole('heading', { name }).closest('section');
}

function expectTitleOrder(section: HTMLElement, titles: string[]) {
  for (let index = 0; index < titles.length - 1; index += 1) {
    const current = within(section).getByText(titles[index]);
    const next = within(section).getByText(titles[index + 1]);
    expect(Boolean(current.compareDocumentPosition(next) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);
  }
}

function formatTestDate(value: string) {
  return new Date(value).toLocaleDateString(undefined, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  });
}

function favoriteLibraryEntry(mediaType: 'tv' | 'movie', tmdbId: number, title: string) {
  return showLibraryEntry({
    mediaType,
    tmdbId,
    title,
    status: 'planning',
    favorite: true,
    startedAt: null,
    watchedEpisodeCount: 0,
  });
}
