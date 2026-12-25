import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { createTestQueryClient, jsonResponse, requestUrl } from '../testUtils';
import { PostPage } from './PostPage';

const fetchMock = vi.fn<typeof fetch>();
const scrollIntoView = vi.fn();
let postStatus = 200;
let commentsStatus = 200;
let commentIds: string[] = [];

describe('PostPage', () => {
  beforeEach(() => {
    postStatus = 200;
    commentsStatus = 200;
    commentIds = Array.from({ length: 150 }, (_, index) => `c${index + 1}`);
    vi.stubGlobal('fetch', fetchMock);
    Element.prototype.scrollIntoView = scrollIntoView;
    fetchMock.mockImplementation(async (input, init) => {
      const url = requestUrl(input);
      if (url.pathname === '/api/auth/me') {
        return jsonResponse({ id: 'user-1', username: 'duckfan', email: 'duck@example.com', avatarUrl: null });
      }
      if (url.pathname === '/api/posts/p1') {
        return postStatus === 200 ? jsonResponse(post) : jsonResponse({ message: 'nope' }, postStatus);
      }
      if (init?.method === 'POST') {
        const id = `c${commentIds.length + 1}`;
        commentIds.push(id);
        return jsonResponse(comment(id));
      }
      if (commentsStatus !== 200) return jsonResponse({ message: 'nope' }, commentsStatus);
      const page = Number(url.searchParams.get('page'));
      return jsonResponse({
        content: commentIds.slice(page * 100, page * 100 + 100).map(comment),
        page,
        size: 100,
        totalElements: commentIds.length,
        totalPages: Math.ceil(commentIds.length / 100),
        last: (page + 1) * 100 >= commentIds.length,
      });
    });
  });

  afterEach(() => {
    fetchMock.mockReset();
    scrollIntoView.mockReset();
    delete (Element.prototype as Partial<Element>).scrollIntoView;
  });

  test('says a post is missing only for a 404', async () => {
    postStatus = 404;
    const first = renderPage();
    expect(await screen.findByText('Post not found')).toBeInTheDocument();
    first.unmount();

    postStatus = 500;
    renderPage();
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not load this post.');
    expect(screen.queryByText('Post not found')).not.toBeInTheDocument();

    postStatus = 200;
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('the post')).toBeInTheDocument();
  });

  test('keeps a loaded post when refreshing it fails', async () => {
    const { queryClient } = renderPage();
    expect(await screen.findByText('the post')).toBeInTheDocument();

    postStatus = 500;
    await queryClient.invalidateQueries({ queryKey: ['post', 'p1'] });

    expect(screen.getByText('the post')).toBeInTheDocument();
    expect(screen.queryByText('Post not found')).not.toBeInTheDocument();
  });

  test('loads the remaining comments on request', async () => {
    renderPage();
    expect(await screen.findByText('body c100')).toBeInTheDocument();
    expect(screen.queryByText('body c101')).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Load more comments' }));

    expect(await screen.findByText('body c150')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Load more comments' })).not.toBeInTheDocument();
  });

  test('loads pages until a linked comment is found and scrolls to it once', async () => {
    const { queryClient } = renderPage('#comment-c140');
    expect(await screen.findByText('body c140')).toBeInTheDocument();
    await waitFor(() => expect(scrollIntoView).toHaveBeenCalledTimes(1));

    commentIds.push('c151');
    await queryClient.invalidateQueries({ queryKey: ['post-comments', 'p1'] });

    expect(await screen.findByText('body c151')).toBeInTheDocument();
    expect(scrollIntoView).toHaveBeenCalledTimes(1);
  });

  test('shows a newly posted comment that lands on a later page', async () => {
    renderPage();
    await screen.findByText('body c100');

    await userEvent.type(screen.getByPlaceholderText('Write a comment…'), 'hi');
    await userEvent.click(screen.getByRole('button', { name: 'Comment' }));

    expect(await screen.findByText('body c151')).toBeInTheDocument();
  });

  test('offers a retry when comments fail to load', async () => {
    commentsStatus = 500;
    renderPage();
    expect(await screen.findByText('Could not load comments.')).toBeInTheDocument();
    expect(screen.queryByText('No comments yet')).not.toBeInTheDocument();

    commentsStatus = 200;
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('body c1')).toBeInTheDocument();
  });
});

const post = {
  id: 'p1',
  feedItemType: 'post',
  actor: { id: 'user-2', username: 'reviewer', avatarUrl: null },
  media: null,
  body: 'the post',
  activityType: null,
  seasonNumber: null,
  episodeNumber: null,
  createdAt: '2026-04-22T18:00:00Z',
  likeCount: 0,
  commentCount: 150,
  likedByViewer: false,
};

function comment(id: string) {
  return {
    id,
    author: { id: 'user-3', username: 'commenter', avatarUrl: null },
    replyToUser: null,
    parentCommentId: null,
    body: `body ${id}`,
    createdAt: '2026-04-22T18:00:00Z',
  };
}

function renderPage(hash = '') {
  const queryClient = createTestQueryClient();
  const view = render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[`/posts/p1${hash}`]}>
        <Routes>
          <Route path="/posts/:postId" element={<PostPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return { ...view, queryClient };
}
