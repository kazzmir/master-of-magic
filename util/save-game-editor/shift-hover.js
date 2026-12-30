// Browser input adapter only: follow the same Go-rendered link as a tile click.
const map = document.querySelector(".world");
const panel = document.querySelector('iframe[name="tile-details"]');
let hovered;

map.addEventListener("pointermove", event => {
    const link = event.shiftKey && event.pointerType === "mouse"
        ? event.target.closest('a[target="tile-details"]') : null;
    if (link === hovered) return;
    hovered = link;
    if (link) panel.contentWindow.location.replace(link.getAttribute("href"));
});

map.addEventListener("pointerleave", () => { hovered = null; });
map.addEventListener("click", () => { hovered = null; });
