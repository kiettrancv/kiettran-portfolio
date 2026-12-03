(() => {
  const root = document.documentElement;
  const key = "kiettran-theme";
  const modes = ["system", "light", "dark"];
  let value = modes.includes(root.dataset.defaultTheme) ? root.dataset.defaultTheme : "system";

  try {
    const saved = localStorage.getItem(key);
    if (modes.includes(saved)) value = saved;
  } catch {
    // The selected default still applies when browser storage is unavailable.
  }

  root.dataset.theme = value;
  window.addEventListener("DOMContentLoaded", () => {
    const button = document.querySelector("[data-theme-toggle]");
    if (!button) return;

    const setTheme = () => {
      root.dataset.theme = value;
      const next = modes[(modes.indexOf(value) + 1) % modes.length];
      const label = `Theme: ${value}. Switch to ${next}.`;
      button.setAttribute("aria-label", label);
      button.title = label;
    };

    setTheme();
    button.hidden = false;
    button.addEventListener("click", () => {
      value = modes[(modes.indexOf(value) + 1) % modes.length];
      try {
        localStorage.setItem(key, value);
      } catch {
        // Keep the in-page preference for the current visit.
      }
      setTheme();
    });
  }, { once: true });
})();
