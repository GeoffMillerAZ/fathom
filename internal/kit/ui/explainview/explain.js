// Optional enhancement for the card of words, which a button opens without it. A word shows its
// own entry beside it: when a pointer rests on it, when it gets the focus from the keyboard, or
// when a finger taps it. The words are all in the page already. A link to a record, a request or a piece of
// evidence shows in the same card what it leads to, which its own address answers.
(() => {
  if (window.__ake) return;
  window.__ake = true;
  document.documentElement.classList.add("has-ake");
  let tip, on, shown, before, held, timer, soon, keyed, back, want, finger = false; // held is the element with the focus whose word is shown, keyed the one whose card may come
  const word = (e) => e.target.closest?.("[data-ake]");
  // A link that leads to one thing of the app, unless all of it stands beside the link already.
  const begins = (document.documentElement.dataset.akCards ?? "").split(" ").filter(Boolean), told = new Map();
  const thing = (u) => u.pathname + [...new URLSearchParams(u.search)].filter(([k, v]) => /(^|\.)sel$/.test(k) && v);
  const at = (hash) => { try { return document.getElementById(decodeURIComponent(hash.slice(1))); } catch { return null; } };
  const listed = (a) => begins.find((b) => a.pathname + "?" === b ? /[?&]([^=&]*\.)?sel=./.test(a.search) : b.endsWith("/") && a.pathname.startsWith(b) && a.pathname.length > b.length);
  const leads = (e) => {
    const a = begins.length && e.target.closest?.("a[href]");
    if (!a || a.origin !== location.origin || a.closest("nav,svg,[data-ake],[data-ak-plain],[data-akc-row],[data-akt]")) return;
    // Of the thing that this page is about, only a part that stands elsewhere has more to say.
    if (listed(a) && (thing(a) !== thing(location) || /^#aki-(claim|evidence|search|question|step)-/.test(a.hash) && !at(a.hash)?.contains(a))) return a;
  };
  // The marks of the same thing in the pictures of this page stand out while somebody points at a link to it. A control
  // keeps the thing that is open in its address, so only words that stand for it light its mark, which then is the current one.
  let lit = [];
  const light = (a) => {
    for (const e of lit) e.classList.remove("is-lit", "has-lit");
    lit = [];
    if (!a || a.closest(".akv") || !/[?&]([^=&]*\.)?sel=./.test(a.search) && (a.origin !== location.origin || !listed(a))) return;
    const to = thing(a), open = to === thing(location);
    if (open && !a.matches('.ake-to:not([href^="#"])')) return;
    for (const m of document.querySelectorAll(".akv a.akv-m")) if (open ? m.matches("[aria-current]") : thing(new URL(m.getAttribute("href") ?? "", location)) === to) lit.push(m, m.closest(".akv"));
    for (const e of lit) e.classList.add(e.matches(".akv") ? "has-lit" : "is-lit");
  };
  const tell = (a) => {
    const address = a.pathname + a.search + a.hash;
    if (!(told.get(address)?.until > Date.now())) told.set(address, { until: Date.now() + 60000, says: fetch(a.pathname + a.search, { headers: { Accept: "text/html", "Ak-Card": "#" + a.hash.slice(1) }, credentials: "same-origin", cache: "no-store" })
      .then(async (res) => {
        if (res.status >= 500) told.delete(address); // the next time it may be well again
        return res.ok && res.headers.has("Ak-Card") && !res.redirected ? new DOMParser().parseFromString(await res.text(), "text/html").body.childNodes : null;
      }).catch(() => void told.delete(address)) });
    return told.get(address).says;
  };
  const close = () => {
    clearTimeout(timer);
    want = undefined;
    if (!on) return;
    on.classList.remove("is-asked");
    before ? (held ?? on).setAttribute("aria-describedby", before) : (held ?? on).removeAttribute("aria-describedby");
    on = held = before = undefined;
    if (tip.isConnected && tip.matches(":popover-open")) tip.hidePopover();
  };
  // Below the word, or above it where there is more room, and never over it.
  const place = () => {
    tip.style.maxHeight = "";
    const at = on.getBoundingClientRect(), box = tip.getBoundingClientRect(), gap = 8, edge = 12;
    const under = innerHeight - edge - at.bottom - gap, over = at.top - gap - edge, below = box.height <= under || over < under;
    tip.style.maxHeight = Math.max(below ? under : over, 96) + "px"; // what does not fit can be scrolled
    tip.style.left = Math.max(edge, Math.min(at.left - 14, document.documentElement.clientWidth - box.width - edge)) + "px";
    tip.style.top = (below ? at.bottom + gap : at.top - gap - Math.min(box.height, Math.max(over, 96))) + "px";
  };
  const mark = () => {
    on.classList.add("is-asked");
    const el = held ?? on, ids = (el.getAttribute("aria-describedby") ?? "").split(" ").filter((id) => id && id !== tip.id);
    before = ids.join(" "); // what the page itself says about it is said as well
    el.setAttribute("aria-describedby", [...ids, tip.id].join(" "));
  };
  // What is around the word is another page now. The word itself may still be there.
  const again = () => { if (!on?.isConnected || on.href !== shown) return close(); mark(); place(); };
  const open = (el, focused) => {
    clearTimeout(timer);
    if (el === on && !focused) return;
    if (!el.dataset.ake) return link(el, focused);
    const entry = document.getElementById(el.dataset.ake);
    // Next to the card of words, where the signs before them have their colors.
    if (entry) show(el, focused, entry.cloneNode(true).childNodes, entry.closest(".ake").parentElement);
  };
  const link = async (a, focused) => {
    want = a;
    const asked = a.href, says = await tell(a);
    if (keyed && keyed === focused) keyed = undefined;
    if (want !== a || !a.isConnected || a.href !== asked || !says?.length) return;
    if (a.title) { a.ariaDescription = a.title; a.removeAttribute("title"); } // the browser would write it over the card
    show(a, focused, [...says].map((n) => n.cloneNode(true)), a.closest("dialog,[popover]") ?? document.body);
  };
  const show = (el, focused, says, home) => {
    close();
    if (!tip) {
      tip = Object.assign(document.createElement("div"), { className: "ake-tip", id: "ake-tip", role: "tooltip", popover: "manual" });
      tip.dataset.aklKeep = "";
      tip.addEventListener("pointerenter", () => clearTimeout(timer));
      tip.addEventListener("pointerleave", (e) => { if (e.pointerType === "mouse" && !held) later(close, 200); });
    }
    if (tip.parentElement !== home) home.append(tip);
    tip.replaceChildren(...says);
    on = el;
    shown = el.href;
    held = focused;
    keyed = undefined;
    mark();
    tip.showPopover();
    place();
  };
  const later = (what, ms) => { clearTimeout(timer); timer = setTimeout(what, ms); };

  addEventListener("pointerdown", (e) => { finger = e.pointerType !== "mouse"; if (on && !tip.contains(e.target) && (word(e) ?? leads(e)) !== on) close(); want = undefined; }, true);
  addEventListener("pointerover", (e) => {
    if (e.pointerType !== "mouse" || held || keyed) return; // what a key asked for stays until the key goes on
    const el = word(e) ?? leads(e);
    if (!tip?.contains(e.target)) light(e.target.closest?.("a[href]"));
    if (el !== want) want = undefined;
    if (el && el !== on) later(() => open(el), on ? 60 : 350);
    else if (el) clearTimeout(timer);
    else if (!tip?.contains(e.target)) on ? later(close, 200) : clearTimeout(timer);
  });
  document.documentElement.addEventListener("pointerleave", () => { if (!held && !keyed) light(); if (!held) later(close, 200); });
  // The first tap on a term in a sentence asks, and the second one goes to its page. This comes before
  // the script of a list, which follows every link inside it.
  addEventListener("click", (e) => {
    const el = finger && word(e);
    if (!el || el === on || !el.matches(".ake-word") || !document.getElementById(el.dataset.ake)) return;
    e.preventDefault();
    e.stopPropagation();
    open(el);
  }, true);
  // A script replaced a part of the page. The words in it have their meanings in the page it came from.
  document.addEventListener("ak:page", ({ detail }) => {
    told.clear();
    for (const card of detail?.page?.querySelectorAll(".ake[id]") ?? []) {
      const old = document.getElementById(card.id);
      if (old?.matches(":popover-open")) continue; // somebody reads it
      if (old) old.replaceWith(document.importNode(card, true));
      else (document.querySelector("main") ?? document.body).append(document.importNode(card, true));
    }
    again();
  });
  // A tap on a link follows the link. On any other word it asks.
  addEventListener("click", (e) => {
    const el = word(e);
    if (e.target.closest?.("[popovertarget]")) return close();
    // Where a whole card is one link, the word lies above it. A mouse asks by resting, so its click is for the link.
    const link = !finger && el?.closest("[data-akc-row]")?.querySelector("a.akc-title");
    if (link && !e.target.closest("a[href]") && getComputedStyle(link, "::after").position === "absolute") return link.click();
    if (!finger || !el) return;
    if (e.target.closest("a[href],button,summary,label")) return;
    el === on ? close() : open(el);
  });
  addEventListener("focusin", (e) => {
    const el = word(e) ?? leads(e);
    if (e.target.matches(":focus-visible")) light(e.target.closest("a[href]"));
    if (!el || back || !e.target.matches(":focus-visible")) return;
    if (el.dataset.ake) return open(el, e.target);
    clearTimeout(soon);
    keyed = e.target;
    soon = setTimeout(() => open(el, e.target), 700); // who goes on with the Tab key asks for none of the links on the way
  });
  addEventListener("focusout", (e) => { light(); clearTimeout(soon); keyed = undefined; if (on?.contains(e.target)) close(); else if (want === e.target || !on) { clearTimeout(timer); want = undefined; } });
  addEventListener("keydown", (e) => {
    const card = e.key === "Escape" && document.querySelector(".ake:popover-open");
    if (e.key !== "Escape" || !(on || card)) return;
    e.preventDefault(); // the page has other uses for this key
    e.stopPropagation();
    if (on) return close();
    back = true; // the word that opened the card gets the focus again, and nobody asked it
    card.hidePopover();
    back = false;
  }, true);
  addEventListener("scroll", (e) => { if (on && !tip.contains(e.target)) held ? place() : close(); }, { capture: true, passive: true });
  for (const type of ["resize", "pagehide"]) addEventListener(type, close);
})();
