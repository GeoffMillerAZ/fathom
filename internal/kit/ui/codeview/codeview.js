// Adds a button that copies the lines, also to code that arrives later.
(() => {
  if (window.__akx || !navigator.clipboard) return;
  window.__akx = true;
  const prepare = () => document.querySelectorAll("[data-akx-copy]:not([data-live])").forEach((box) => {
    box.dataset.live = "";
    const button = document.createElement("button");
    button.type = "button";
    button.className = "akx-copy";
    button.textContent = "Copy";
    button.setAttribute("aria-live", "polite");
    box.prepend(button);
    let back;
    button.addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(box.querySelector("code").textContent.replace(/\n$/, ""));
        button.textContent = "Copied";
      } catch {
        button.textContent = "Not allowed";
      }
      clearTimeout(back);
      back = setTimeout(() => (button.textContent = "Copy"), 1600);
    });
  });
  prepare();
  document.addEventListener("ak:page", prepare);
})();
