export const CLIENT_BUILD_MARKER = 'pages-asset-refresh-20260511';

export function markClientBuild(root: HTMLElement = document.documentElement) {
  root.dataset.qtClientBuild = CLIENT_BUILD_MARKER;
}
