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

// The page lies where the title bar would be, so its top moves the window, as a title bar does.
const titleBarHeight = 52;
let pressed = false;
document.addEventListener("mousedown", (event) => {
  pressed = false;
  if (event.button !== 0 || event.ctrlKey || event.clientY >= titleBarHeight) return;
  if (event.clientX >= document.documentElement.clientWidth) return; // the scrollbar
  if (event.target.closest("a, button, input, [contenteditable], dialog, [popover]")) return;

  event.preventDefault(); // selects no text, and the editor keeps the focus
  if (event.detail === 2) webkit.messageHandlers.external.postMessage("wails:drag:doubleclick");
  else pressed = true;
});
document.addEventListener("mouseup", () => (pressed = false));
// Only a move starts the drag, as the page may get no click after it.
document.addEventListener("mousemove", (event) => {
  if (pressed && event.buttons & 1) webkit.messageHandlers.external.postMessage("wails:drag");
  pressed = false;
});

// Until Wails hears this, it holds back what the app runs in the page.
webkit.messageHandlers.external.postMessage("wails:runtime:ready");
