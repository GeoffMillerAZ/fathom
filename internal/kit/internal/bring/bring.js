// One way to put parts of a page in the place of those that stand here, for what somebody pressed. The
// server draws the whole page as always, and what does not fit into this one is opened in the ordinary way.
(() => {
  if (window.akPage) return;
  const calm = matchMedia("(prefers-reduced-motion: reduce)");
  // What goes along when somebody goes back. A part inside another one goes with it.
  const PART = "[data-akc-region],[data-akc],[data-akm]";
  const TAKES = "a[href],button,input,select,textarea,summary,[tabindex]"; // the focus
  const bare = (url) => url.split("#")[0];
  // The addresses of the scripts and styles have the version of the app in them. An extension of the browser
  // may add others, and so does the command that serves an app while it is written.
  const made = (d) => [...d.querySelectorAll("script[src]:not([data-ak-with]),link[rel=stylesheet]:not([data-ak-with])")].map((e) => e.src || e.href).filter((a) => a.startsWith(location.origin + "/") && !a.startsWith(location.origin + "/_dev/")).join(" ");
  const version = made(document);
  let request, shown = bare(location.href);
  // A piece of another page has an address of its own. What somebody presses in it changes the piece, and the
  // page around it stays, with its address.
  const PIECE = "[data-ak-piece]", asking = new Map();
  const pieceOf = (e) => e?.closest?.(PIECE);
  const at = (e) => new URL(pieceOf(e)?.dataset.akPiece ?? location.href, location.href);

  // read is the page in an answer, which version of the app it is from, and whether the scripts on this page
  // understand it.
  const read = (text) => {
    const page = new DOMParser().parseFromString(text, "text/html");
    for (const n of page.querySelectorAll("noscript")) n.textContent = n.innerHTML; // it is text for a browser with scripts
    const from = made(page);
    return { page, from, same: from === version };
  };

  // A part of the kit that not every page shows has files of its own, and what comes names those that it needs.
  // have loads the ones that this page has not loaded yet, before anything of it is shown.
  // Only files of the kit are loaded, from where the first script of this page came. Text that somebody wrote
  // into a page can look like a name.
  const home = document.currentScript?.src.match(/^.*\/_app\//)?.[0];
  const files = (d) => [...d.querySelectorAll("[data-ak-with]")].flatMap((e) => e.href || e.src || e.dataset.akWith.split(" ").filter(Boolean).map((a) => new URL(a, location.href).href)).filter((a) => home && a.startsWith(home));
  const had = new Map([...document.querySelectorAll("link[data-ak-with],script[data-ak-with]")].map((e) => [e.href || e.src, true]));
  const load = (address) => new Promise((done, failed) => {
    const css = /\.css$/.test(address), e = document.createElement(css ? "link" : "script");
    Object.assign(e, css ? { rel: "stylesheet", href: address } : { src: address, async: false }, { onload: done, onerror: () => { had.delete(address); e.remove(); failed(new Error(address)); } });
    e.dataset.akWith = "";
    // The names are in the order in which the styles build on each other, and those of the project are the last.
    document.head.insertBefore(e, css ? [...document.head.querySelectorAll("link[data-ak-with],link[data-ak-own]")].find((x) => "akOwn" in x.dataset || x.href > address) ?? null : null);
  });
  addEventListener("error", (e) => e.target.dataset?.akWith !== undefined && had.delete(e.target.src || e.target.href), true); // the next press tries it again
  for (const e of document.querySelectorAll("link[data-ak-with]")) if (!e.sheet) had.delete(e.href);
  const have = (d) => Promise.race([Promise.all(files(d).map((a) => had.get(a) ?? had.set(a, load(a)).get(a))), new Promise((_, late) => setTimeout(() => late(new Error("A file of the page did not come.")), 20_000))]);

  // What could not be shown in a piece is said there, with the way to its own page. What it showed stays.
  const sorry = (box, url, why) => {
    const p = Object.assign(document.createElement("p"), { className: "akh-sorry", textContent: why + " " });
    p.setAttribute("role", "alert");
    p.append(Object.assign(document.createElement("a"), { href: url, textContent: "Open it on its own page" }));
    box.querySelector(":scope > .akh-sorry")?.remove();
    box.querySelector(":scope > figcaption").before(p);
    return false;
  };

  // near is the closest element that is meant, without leaving the piece that e stands in.
  const near = (e, selector) => { const is = e?.closest?.(selector), box = pieceOf(e); return is && (!box || box.contains(is)) ? is : null; };

  // Only a page of the app may stand in the place of a part. A file to download can have the same words in it.
  const page = (res, box) => /^text\/html\b/.test(res.headers.get("Content-Type")) && (!box || res.headers.get("Ak-Piece") === box.id);

  // bring asks for an address and replaces parts, which it finds again by their IDs. before sees each part and
  // the one that comes. place puts the focus where it belongs, and without it the focus stays or goes to the
  // nearest thing around it. Who went on somewhere else in the meantime, such as into a field, is left there, and the
  // answer is "aside". It is false when the browser opens the page instead, or something newer was asked for.
  async function bring(parts, url, { push = true, focus, before, place } = {}) {
    parts = [parts].flat();
    const began = document.activeElement;
    const box = pieceOf(parts[0]);
    const mine = new AbortController();
    if (box) {
      asking.get(box.id)?.abort();
      asking.set(box.id, mine);
      parts = [box];
      push = false;
    } else {
      request?.abort();
      request = mine;
      for (const e of document.querySelectorAll(PART)) if (!pieceOf(e)) e.removeAttribute("aria-busy");
    }
    for (const e of parts) e.setAttribute("aria-busy", "true");
    const open = (why = "This app was changed since you opened the page.") => { if (box) return sorry(document.getElementById(box.id) ?? box, url, why); if (bare(new URL(url, location.href).href) === bare(location.href)) location.replace(bare(url)); else location.assign(url); return false; };
    try {
      const res = await fetch(url, { signal: mine.signal, headers: { Accept: "text/html", ...(box && { "Ak-Piece": box.id }) }, credentials: "same-origin" });
      if (!page(res, box) && !res.redirected) return open(box ? "The app could not show this." : undefined);
      const { page: next, same } = read(await res.text());
      if (box ? next.getElementById(box.id)?.dataset.akMade === box.dataset.akMade : same) await have(next); // after a release, the styles of the new one do not fit this page
      if (mine.signal.aborted) return false;
      const pairs = parts.map((e) => [document.getElementById(e.id), next.getElementById(e.id)]);
      if (box && (res.redirected || !pairs[0][1])) return open(res.redirected ? "The app sent this somewhere else. You may have to sign in again." : "The app could not show this.");
      if (res.redirected || !(box ? pairs[0][1].dataset.akMade === box.dataset.akMade : same) || pairs.some(([was, next]) => !was || !next)) return open();
      const active = document.activeElement, around = []; // where the focus goes when its own place is gone, such as the last pin
      const inside = pairs.some(([was]) => was.contains(active));
      const aside = !inside && active !== began && active !== document.body; // the reader went on to something else, such as a field
      for (let e = inside && active; e; e = e.parentElement) if (e.id) around.push(e.id);
      const typed = inside && active.type === "search" ? [active.value, active.selectionStart] : null;
      for (const [was, next] of pairs) {
        const known = new Map([...was.querySelectorAll("details[id]")].map((d) => [d.id, d.open]));
        for (const d of next.querySelectorAll("details[id]")) d.open = known.get(d.id) ?? d.open;
        before?.(was, next);
      }
      if (push) history.pushState({ ak: parts[0].id }, "", url);
      if (box) history.replaceState({ ...history.state, pieces: { ...history.state?.pieces, [box.id]: pairs[0][1].dataset.akPiece } }, "");
      else if (next.title) document.title = next.title;
      shown = bare(location.href);
      const swap = () => {
        for (const [was, next] of pairs) was.replaceWith(next);
        document.dispatchEvent(new CustomEvent("ak:page", { detail: { page: next, asked: true, piece: box && pairs[0][1] } }));
        if (aside) return;
        if (place) return place(pairs[0][1]);
        const to = [focus, ...around].map((x) => x && document.getElementById(x)).find(Boolean);
        if (!to) return;
        if (!to.matches(TAKES)) to.tabIndex = -1;
        if (typed && to.type === "search") { to.value = typed[0]; to.setSelectionRange(typed[1], typed[1]); }
        to.focus({ preventScroll: true });
      };
      if (document.startViewTransition && !calm.matches && !typed) await document.startViewTransition(swap).updateCallbackDone;
      else swap();
      return aside ? "aside" : true;
    } catch (e) {
      return e.name !== "AbortError" && open("The app does not answer.");
    } finally {
      if ((box ? asking.get(box.id) : request) === mine) {
        if (box) asking.delete(box.id);
        for (const e of parts) document.getElementById(e.id)?.removeAttribute("aria-busy");
      }
    }
  }

  // renew asks again for a piece that the reader changed, when the page around it was drawn again. One that they are in
  // is left alone, and the answer is false.
  const drawn = new WeakMap(), quiet = (e) => { const c = e.cloneNode(true); for (const t of c.querySelectorAll("time,.akh-sorry")) t.remove(); return c.innerHTML; };
  async function renew(box) {
    const busy = () => asking.get(box.id) || !box.isConnected || box.contains(document.activeElement) || box.matches(":hover");
    if (busy()) return false;
    const res = await fetch(box.dataset.akPiece, { headers: { Accept: "text/html", "Ak-Piece": box.id }, credentials: "same-origin" });
    const is = page(res, box) && !res.redirected && read(await res.text()).page.getElementById(box.id);
    if (!is || is.dataset.akMade !== box.dataset.akMade) return false;
    await have(is.ownerDocument);
    if (busy()) return false;
    const now = quiet(is);
    if (drawn.get(box) === now) return true;
    drawn.set(is, now);
    for (const d of is.querySelectorAll("details[id]")) d.open = document.getElementById(d.id)?.open ?? d.open;
    // What the reader looks at stays where it is when something above it becomes higher.
    const over = box.getBoundingClientRect();
    box.replaceWith(is);
    document.dispatchEvent(new CustomEvent("ak:page", { detail: { page: is.ownerDocument, piece: is } }));
    if (over.top < 0 && over.bottom < innerHeight / 2) scrollBy({ top: is.getBoundingClientRect().bottom - over.bottom, behavior: "instant" });
    return true;
  }

  // Who comes back to a page finds its pieces as they left them.
  const again = async () => {
    for (const [id, url] of Object.entries(history.state?.pieces ?? {})) {
      const box = document.getElementById(id);
      if (box?.matches(PIECE) && box.dataset.akPiece !== url) bring(box, url);
    }
  };
  if (document.readyState === "complete") again(); else addEventListener("load", again);

  addEventListener("popstate", () => {
    if (bare(location.href) === shown) return; // only the place in the page is another one
    const parts = [...document.querySelectorAll(PART)].filter((e) => !e.parentElement.closest(PART) && !pieceOf(e));
    if (parts.length) bring(parts, location.href, { push: false });
  });

  // shown is the address of the page as it is drawn, without the place in it.
  window.akPage = { read, have, bring, renew, version, at, near, pieceOf, shown: () => shown };
})();
