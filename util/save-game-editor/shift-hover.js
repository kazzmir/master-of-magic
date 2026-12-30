// Keep the map outline in sync with the tile rendered by the Go server.
const map = document.querySelector(".world");
const panel = document.querySelector('iframe[name="tile-details"]');
const outline = map.querySelector(".tile-outline");
function markSelection() {
    const transform = panel.contentDocument?.body?.dataset.tileTransform;
    if (transform) outline.setAttribute("transform", transform);
}
panel.addEventListener("load", markSelection);
markSelection();

// Shift-hover follows the same Go-rendered link as a tile click.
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
