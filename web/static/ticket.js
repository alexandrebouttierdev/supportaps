"use strict";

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
