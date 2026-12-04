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

  const selectAll = document.querySelector("[data-select-records]");
  if (selectAll) {
    const publicationForm = selectAll.form;
    const records = Array.from(publicationForm.querySelectorAll('input[name="selection"]:enabled'));
    if (records.length > Number(publicationForm.dataset.publicationLimit)) {
      publicationForm.querySelector("[data-selection-limit]").hidden = false;
    } else if (records.length) {
      const updateSelectAll = () => {
        const checked = records.filter(record => record.checked).length;
        selectAll.checked = checked === records.length;
        selectAll.indeterminate = checked > 0 && checked < records.length;
      };

      selectAll.addEventListener("change", () => {
        for (const record of records) record.checked = selectAll.checked;
        updateSelectAll();
      });
      for (const record of records) record.addEventListener("change", updateSelectAll);
      window.addEventListener("pageshow", updateSelectAll);
      updateSelectAll();
      selectAll.closest("label").hidden = false;
      publicationForm.querySelector("[data-selection-heading]").hidden = true;
    }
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
