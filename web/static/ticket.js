"use strict";

for (const input of document.querySelectorAll(".file-picker input")) {
    input.addEventListener("change", () => {
        const label = input.parentElement.querySelector("span");
        const file = input.files && input.files[0];
        label.textContent = file ? file.name : "Choisir une image";
    });
}

for (const select of document.querySelectorAll("[data-canned-response]")) {
    select.addEventListener("change", () => {
        if (select.value === "") {
            return;
        }
        const message = select.form.elements.namedItem("message");
        message.value = message.value ? message.value + "\n\n" + select.value : select.value;
        select.value = "";
        message.focus();
    });
}
