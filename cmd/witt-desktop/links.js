// The window cannot leave witt or open a tab by itself, so the app does it.
document.addEventListener("click", (event) => {
  const link = event.target.closest?.("a[href]");
  // In the editor a click on a link places the caret.
  if (!link || event.defaultPrevented || link.isContentEditable) return;

  const inWitt = link.protocol === location.protocol;
  const otherSite = inWitt && link.host !== location.host; // written without a scheme, as //example.com
  if (inWitt && !otherSite && link.target !== "_blank") return;

  event.preventDefault();
  const href = otherSite ? link.href.replace(link.protocol, "https:") : link.href;
  // Wails keeps the messages that start with "wails:" for itself, and so do the addresses of witt.
  webkit.messageHandlers.external.postMessage("open " + href);
});
