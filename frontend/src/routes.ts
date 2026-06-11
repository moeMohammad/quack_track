import type { PageId } from './types';

export function pathForPage(page: PageId) {
  switch (page) {
    case 'profile':
      return '/profile';
    case 'browse':
      return '/browse';
    case 'shows':
      return '/profile/shows';
    case 'movies':
      return '/profile/movies';
    case 'social':
      return '/social';
    case 'contact':
      return '/contact';
    case 'admin':
      return '/admin';
    case 'notifications':
      return '/notifications';
    case 'login':
      return '/login';
    case 'signup':
      return '/signup';
    case 'legal':
      return '/about';
    case 'settings':
      return '/settings/account';
    case 'home':
    default:
      return '/';
  }
}
