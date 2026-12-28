// Runs before the first paint, so that a device theme does not flash.
(() => {
  const root = document.documentElement;
  const device = matchMedia('(prefers-color-scheme: dark)');
  const apply = () => {
    if (root.dataset.theme !== 'system') return;
    root.dataset.bsTheme = device.matches ? 'dark' : 'light';
    document.dispatchEvent(new Event('themechange'));
  };
  apply();
  device.addEventListener('change', apply);
})();
