(() => {
  const types = PerformanceObserver.supportedEntryTypes;
  const metrics = {lcp: null, cls: null, blocking: null};
  const observe = (type, fn) => {
    if (types.includes(type)) new PerformanceObserver(list => {
      for (const entry of list.getEntries()) fn(entry);
    }).observe({type, buffered: true});
  };
  observe('largest-contentful-paint', entry => metrics.lcp = entry.startTime);
  let first = 0, last = 0, total = 0;
  if (types.includes('layout-shift')) metrics.cls = 0;
  observe('layout-shift', entry => {
    if (entry.hadRecentInput) return;
    if (!total || entry.startTime - last >= 1000 || entry.startTime - first >= 5000) {
      first = entry.startTime;
      total = 0;
    }
    last = entry.startTime;
    total += entry.value;
    metrics.cls = Math.max(total, metrics.cls);
  });
  if (types.includes('longtask')) metrics.blocking = 0;
  observe('longtask', entry => {
    const fcp = performance.getEntriesByName('first-contentful-paint')[0];
    if (fcp && entry.startTime >= fcp.startTime) metrics.blocking += Math.max(0, entry.duration - 50);
  });
  window.__zincMetrics = metrics;
})();
