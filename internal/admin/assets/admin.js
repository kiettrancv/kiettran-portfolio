(() => {
  const toggle = document.querySelector(".sidebar-toggle");
  const modules = document.querySelector("#cms-modules");
  if (toggle && modules) {
    const compact = window.matchMedia("(max-width: 690px)");
    let expanded = false;

    const renderMenu = () => {
      const focusedInside = modules.contains(document.activeElement);
      toggle.hidden = !compact.matches;
      modules.hidden = compact.matches && !expanded;
      toggle.setAttribute("aria-expanded", String(!modules.hidden));
      if (modules.hidden && focusedInside) toggle.focus();
    };

    toggle.addEventListener("click", () => {
      expanded = !expanded;
      renderMenu();
    });
    toggle.closest(".sidebar").addEventListener("keydown", event => {
      if (event.key !== "Escape" || !compact.matches || !expanded) return;
      expanded = false;
      renderMenu();
      toggle.focus();
    });
    compact.addEventListener("change", renderMenu);
    renderMenu();
  }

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
