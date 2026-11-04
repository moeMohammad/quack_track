// `standalone` is Apple-only: true when launched from the Home Screen, false in a
// Safari tab, and undefined everywhere else.
type AppleNavigator = Pick<Navigator, 'userAgent' | 'maxTouchPoints'> & { standalone?: boolean };

// Chrome and Firefox omit Safari's "Version/" token; Edge, Opera, and DuckDuckGo keep it.
const OTHER_IOS_BROWSERS = /EdgiOS|OPT\/|Ddg\//;

export function isIosHomeScreenApp(nav: AppleNavigator = navigator) {
  return nav.standalone === true;
}

export function canAddToHomeScreenFromSafari(nav: AppleNavigator = navigator) {
  const { userAgent } = nav;
  // iPadOS Safari identifies itself as a Mac, so touch support tells them apart.
  const isIos = /iPhone|iPad|iPod/.test(userAgent) || (/Macintosh/.test(userAgent) && nav.maxTouchPoints > 1);
  const isSafari = /Version\/[\d.]+.*Safari\//.test(userAgent) && !OTHER_IOS_BROWSERS.test(userAgent);
  return isIos && isSafari && nav.standalone === false;
}
