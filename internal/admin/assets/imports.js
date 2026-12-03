const importDrop = document.querySelector("[data-import-drop]");
if (importDrop) {
  const fileInput = importDrop.querySelector("input[type=file]");
  importDrop.addEventListener("dragover", event => {
    if (!event.dataTransfer.types.includes("Files")) return;
    event.preventDefault();
    importDrop.setAttribute("data-active", "");
  });
  importDrop.addEventListener("dragleave", () => importDrop.removeAttribute("data-active"));
  importDrop.addEventListener("drop", event => {
    if (!event.dataTransfer.files.length) return;
    event.preventDefault();
    fileInput.files = event.dataTransfer.files;
    importDrop.removeAttribute("data-active");
  });
}

const importSelect = document.querySelector("[data-import-select]");
if (importSelect) {
  importSelect.closest("label").hidden = false;
  importSelect.addEventListener("change", () => {
    for (const checkbox of importSelect.form.querySelectorAll("input[name=changes]")) {
      checkbox.checked = importSelect.checked;
    }
  });
}
