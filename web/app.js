(() => {
  const assetVersion = new URL(document.currentScript.src).searchParams.get('v') || Date.now().toString();
  const scripts = ['/js/core.js', '/js/inventory.js', '/js/master.js', '/js/transactions.js', '/js/scanner.js', '/js/commercial.js', '/js/business.js', '/js/documents.js'];
  scripts.splice(scripts.length-1,0,'/js/workspace.js','/js/orders.js','/js/insights.js','/js/guide.js');
  let index = 0;

  function loadNext() {
    if (index === scripts.length) {
      if (token && me) {
        showApp();

      } else {
        logout();
      }
      return;
    }
    const script = document.createElement('script');
    script.src = `${scripts[index++]}?v=${encodeURIComponent(assetVersion)}`;
    script.onload = loadNext;
    script.onerror = () => console.error(`Unable to load ${script.src}`);
    document.head.appendChild(script);
  }

  loadNext();
})();
