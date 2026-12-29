// Optional enhancement for collection views: links and the search form update the
// section in place. The server's page stays the only source of what is shown, and
// anything unexpected falls back to ordinary navigation.
(() => {
  if (window.__akc) return;
  window.__akc = true;
  const calm = matchMedia("(prefers-reduced-motion: reduce)");
  const roots = () => document.querySelectorAll("[data-akc]");
  // A page that narrows more than the collection by its view marks the whole part
  // with data-akc-region and an id. That part is then replaced together.
  const region = (el) => akPage.near(el, "[data-akc-region]") || akPage.near(el, "[data-akc]");
  let timer;
  // A place that has a copy for each width names them, and the one that shows is meant.
  const spot = (id) => {
    const el = id && document.getElementById(id), copies = el?.dataset.akcFor?.split(" ").map((x) => document.getElementById(x));
    return copies?.find((x) => x?.checkVisibility()) ?? el;
  };
  // Where the page has to move to show what a link leads to, the reader goes along. A target
  // that is already in view leaves the focus on the link.
  const land = (hash = location.hash) => {
    const el = spot(decodeURIComponent(hash.slice(1))), box = el?.getBoundingClientRect();
    if (!box || (box.top >= 0 && box.top <= innerHeight * 0.7)) return;
    el.scrollIntoView({ block: box.height > innerHeight * 0.7 ? "start" : "center", behavior: calm.matches ? "auto" : "smooth" });
    if (!el.matches("a[href],button,input,select,textarea,summary,[tabindex]")) el.tabIndex = -1;
    el.focus({ preventScroll: true });
  };

  const prepare = () => roots().forEach((r) => { r.dataset.live = ""; });

  async function go(root, url, { push = true, focus } = {}) {
    const piece = akPage.pieceOf(root), hash = piece ? new URL(url, location.href).hash : push && location.hash;
    if (await akPage.bring(root, url, { push, focus }) === true && hash) land(hash);
  }

  const formURL = (form) => {
    const p = new URLSearchParams();
    const type = (form.getAttribute("action") || location.pathname).split("?")[0];
    for (const [k, v] of new FormData(form)) if (v !== "" || form.elements[k]?.tagName === "SELECT") p.append(k, v);
    return p.size ? `${type}?${p}` : type;
  };

  addEventListener("click", (e) => {
    const a = e.target.closest?.("[data-akc] a[href], [data-akc-region] a[data-akc-in]");
    if (!a || !region(a) || a.hasAttribute("download") || e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const to = new URL(a.href.baseVal ?? a.href, location.href); // a mark in a picture is an SVG link
    if (a.getAttribute("target") || "akcPlain" in a.dataset || to.origin !== location.origin) return;
    const piece = akPage.pieceOf(a);
    if ((a.href.baseVal || piece) && to.pathname !== akPage.at(a).pathname) return;
    if (!piece && to.hash && to.href.split("#")[0] === akPage.shown()) return; // the browser goes to a place in this page by itself, and marks it
    e.preventDefault();
    go(region(a), to.href);
  });
  addEventListener("submit", (e) => {
    if (!e.target.matches(".akc-form, [data-akc-region] form[data-akc-in]")) return;
    e.preventDefault();
    go(region(e.target), formURL(e.target));
  });
  addEventListener("change", (e) => {
    if (e.target.matches(".akc-form select")) go(region(e.target), formURL(e.target.form));
  });
  addEventListener("input", (e) => {
    if (!e.target.matches(".akc-form input[type=search]") || e.isComposing) return;
    clearTimeout(timer);
    const id = region(e.target).id, from = e.target.closest("[data-akc]").id;
    timer = setTimeout(() => {
      const root = document.getElementById(id), form = document.getElementById(from)?.querySelector(".akc-form");
      if (!form) return;
      const url = formURL(form);
      history.replaceState({ ak: id }, "", url);
      go(root, url, { push: false });
    }, 180);
  });
  addEventListener("keydown", (e) => {
    if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || e.isComposing) return;
    // A key that is pressed outside of every list is for the one list of the page. One in a piece does not listen then.
    const t = e.composedPath()[0], own = [...roots()].filter((r) => !akPage.pieceOf(r)), root = akPage.near(t, "[data-akc]") || (!akPage.pieceOf(t) && own.length === 1 ? own[0] : null);
    if (!root) return;
    const typing = t.matches?.("input,textarea,select,[contenteditable]");
    if (e.key === "Escape" && !typing) {
      const close = root.querySelector("[data-akc-key=close],.akc-back");
      const row = root.querySelector(".is-open .akc-title")?.id;
      if (close) { e.preventDefault(); go(region(root), close.href, { focus: row }); }
      return;
    }
    if (typing) return;
    if (e.key === "/") { e.preventDefault(); root.querySelector("input[type=search]")?.focus(); return; }
    const step = { j: 1, k: -1 }[e.key];
    if (!step) return;
    const nav = root.querySelector(`.is-full [data-akc-key=${step > 0 ? "next" : "prev"}]`);
    if (nav) { e.preventDefault(); return go(region(root), nav.href); }
    const rows = [...root.querySelectorAll("[data-akc-row] a.akc-title")];
    if (!rows.length) return;
    e.preventDefault();
    const at = rows.findIndex((r) => r.closest("[data-akc-row]").contains(document.activeElement));
    const next = rows[at < 0 ? (step > 0 ? 0 : rows.length - 1) : Math.min(Math.max(at + step, 0), rows.length - 1)];
    next.focus({ preventScroll: true });
    next.scrollIntoView({ block: "nearest" });
  });
  // Pointing at a day marks it in every row, and says what all of them were on it. The words are the page's.
  let mark, on;
  const day = (e) => {
    const svg = e.target.closest?.(".akc-table .akc-days"), table = svg?.closest("table"), head = table?.querySelector("[data-akc-days]");
    if (!head?.getBoundingClientRect().width) { mark?.remove(); on = null; return; } // a phone has no room for the head
    const box = head.getBoundingClientRect(), step = +head.dataset.akcStep * box.width / head.viewBox.baseVal.width, says = JSON.parse(head.dataset.akcDays);
    const x = e.type === "focusin" ? e.target.getBoundingClientRect().left + 1 : e.clientX, n = Math.min(Math.max(Math.floor((x - box.left) / step), 0), says.length - 1);
    if (on === says[n] && mark?.isConnected) return;
    on = says[n];
    mark ??= Object.assign(document.createElement("div"), { className: "akc-at", ariaHidden: "true" });
    const place = table.parentElement, from = place.getBoundingClientRect(), whole = table.getBoundingClientRect();
    if (mark.parentElement !== place) { place.style.position = "relative"; mark.replaceChildren(document.createElement("b")); place.append(mark); }
    const left = box.left - from.left + n * step;
    Object.assign(mark.style, { left: `${left - 1}px`, width: `${step}px`, top: `${box.top - from.top - 2}px`, height: `${whole.bottom - box.top + 2}px` });
    const words = mark.firstChild;
    words.textContent = on;
    words.style.left = `${Math.min(Math.max((step - words.offsetWidth) / 2, -left), from.width - left - words.offsetWidth)}px`;
  };
  for (const type of ["pointerover", "pointermove", "focusin"]) addEventListener(type, day);
  // All days of a head are one stop for the Tab key, and the arrow keys go from day to day. It begins with the last one.
  const stops = () => {
    for (const head of document.querySelectorAll("[data-akc-days]")) {
      const days = [...head.querySelectorAll("a")], here = days.includes(document.activeElement) ? document.activeElement : days.at(-1);
      for (const a of days) a.tabIndex = a === here ? 0 : -1;
    }
  };
  document.addEventListener("keydown", (e) => {
    const days = [...(e.target.closest?.("[data-akc-days]")?.querySelectorAll("a") ?? [])], at = days.indexOf(e.target.closest?.("a"));
    const to = { ArrowLeft: at - 1, ArrowRight: at + 1, Home: 0, End: days.length - 1 }[e.key];
    if (at < 0 || to === undefined || e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return;
    e.preventDefault();
    days[Math.min(Math.max(to, 0), days.length - 1)].focus();
    stops();
  });
  document.addEventListener("ak:page", () => { prepare(); stops(); });
  prepare();
  stops();
  // The browser has gone to the name in the address. Where that stands for copies, go on.
  const arrive = () => { if (location.hash && spot(decodeURIComponent(location.hash.slice(1)))?.id !== decodeURIComponent(location.hash.slice(1))) land(); };
  addEventListener("hashchange", arrive);
  if (document.readyState === "complete") arrive(); else addEventListener("load", arrive);
})();
