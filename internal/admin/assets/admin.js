(() => {
  const form = document.querySelector("[data-watch-changes]");
  if (!form) return;

  let changed = false;
  const markChanged = () => { changed = true; };
  form.addEventListener("input", markChanged);
  form.addEventListener("change", markChanged);
  form.addEventListener("submit", () => { changed = false; });

  window.addEventListener("beforeunload", event => {
    if (!changed) return;
    event.preventDefault();
    event.returnValue = "";
  });
})();
