"use strict";

for (const card of document.querySelectorAll("article[draggable]")) {
    card.addEventListener("dragstart", (event) => {
        event.dataTransfer.setData("text/plain", card.id);
        event.dataTransfer.effectAllowed = "move";
    });
}

for (const column of document.querySelectorAll("[data-column]")) {
    column.addEventListener("dragover", (event) => {
        event.preventDefault();
        event.dataTransfer.dropEffect = "move";
    });
    column.addEventListener("drop", (event) => {
        event.preventDefault();
        const card = document.getElementById(event.dataTransfer.getData("text/plain"));
        if (!card || card.closest("[data-column]") === column) {
            return;
        }
        const form = card.querySelector("form");
        const select = form.elements.namedItem("status");
        select.value = column.dataset.column;
        if (select.value) {
            form.requestSubmit();
        }
    });
}
