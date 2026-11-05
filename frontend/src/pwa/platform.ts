// `standalone` is Apple-only: true when launched from the Home Screen, false in a
// Safari tab, and undefined everywhere else.
export function isIosHomeScreenApp() {
  return (navigator as Navigator & { standalone?: boolean }).standalone === true;
}
