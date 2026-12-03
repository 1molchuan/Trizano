(() => {
  if (window.parent === window || window.__molchuanForwardBridge) return;
  window.__molchuanForwardBridge = true;

  let backDepth = 0;

  function navFlags() {
    const nav = window.navigation;
    if (nav && typeof nav.canGoBack === "boolean") {
      return { canGoBack: nav.canGoBack, canGoForward: Boolean(nav.canGoForward) };
    }
    return { canGoBack: window.history.length > 1, canGoForward: backDepth > 0 };
  }

  function postLocation() {
    const { canGoBack, canGoForward } = navFlags();
    window.parent.postMessage(
      {
        molchuan: 1,
        type: "location",
        url: window.location.href,
        title: document.title || "",
        canGoBack,
        canGoForward,
      },
      "*",
    );
  }

  const origPushState = window.history.pushState.bind(window.history);
  window.history.pushState = function (...args) {
    backDepth = 0;
    const ret = origPushState(...args);
    postLocation();
    return ret;
  };

  const origReplaceState = window.history.replaceState.bind(window.history);
  window.history.replaceState = function (...args) {
    const ret = origReplaceState(...args);
    postLocation();
    return ret;
  };

  window.addEventListener("popstate", postLocation);
  window.addEventListener("hashchange", postLocation);
  window.addEventListener("DOMContentLoaded", () => {
    postLocation();
    const titleEl = document.querySelector("title");
    if (titleEl && typeof MutationObserver !== "undefined") {
      new MutationObserver(postLocation).observe(titleEl, { childList: true, characterData: true, subtree: true });
    }
  });
  window.addEventListener("load", postLocation);

  window.addEventListener("message", (e) => {
    if (e.source !== window.parent) return;
    const msg = e.data;
    if (!msg || msg.molchuan !== 1) return;
    switch (msg.op) {
      case "hit": {
        const result = window.__molchuanAnnotate ? window.__molchuanAnnotate.hit(msg.x, msg.y) : null;
        window.parent.postMessage({ molchuan: 1, id: msg.id, result }, "*");
        break;
      }
      case "region": {
        const result = window.__molchuanAnnotate ? window.__molchuanAnnotate.region(msg.rect) : null;
        window.parent.postMessage({ molchuan: 1, id: msg.id, result }, "*");
        break;
      }
      case "back":
        if (window.history.length > 1) backDepth++;
        window.history.back();
        break;
      case "forward":
        if (backDepth > 0) backDepth--;
        window.history.forward();
        break;
      case "reload":
        window.location.reload();
        break;
      case "location":
        postLocation();
        break;
    }
  });

  postLocation();
})();
