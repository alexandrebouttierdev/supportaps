"use strict";

// Applique le thème avant le premier affichage. Les couleurs suivent --canvas et --text.
var storageKey = "supportops-theme";
var canvas = { light: "#e6ebf1", dark: "#10151c" };
var ink = { light: "#1a2332", dark: "#e7eef6" };

function storedTheme() {
    try {
        var value = localStorage.getItem(storageKey);
        if (value === "light" || value === "dark") {
            return value;
        }
    } catch (error) {
        return "";
    }
    return "";
}

function systemTheme() {
    return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

function resolveTheme() {
    return storedTheme() || systemTheme();
}

function applyTheme(theme) {
    var root = document.documentElement;
    root.setAttribute("data-theme", theme);
    root.style.colorScheme = theme;
    root.style.backgroundColor = canvas[theme];
    root.style.color = ink[theme];
    var pressed = theme === "dark";
    var label = pressed ? "Activer le thème clair" : "Activer le thème sombre";
    var buttons = document.querySelectorAll("[data-theme-toggle]");
    for (var index = 0; index < buttons.length; index += 1) {
        buttons[index].setAttribute("aria-pressed", pressed ? "true" : "false");
        buttons[index].setAttribute("aria-label", label);
    }
}

applyTheme(resolveTheme());

window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", function () {
    if (!storedTheme()) {
        applyTheme(resolveTheme());
    }
});

document.addEventListener("DOMContentLoaded", function () {
    applyTheme(resolveTheme());
});

document.addEventListener("click", function (event) {
    var button = event.target.closest("[data-theme-toggle]");
    if (!button) {
        return;
    }
    var next = document.documentElement.getAttribute("data-theme") === "dark" ? "light" : "dark";
    try {
        localStorage.setItem(storageKey, next);
    } catch (error) {
        /* Le choix reste valable pour cette page si le stockage est interdit. */
    }
    applyTheme(next);
});

document.addEventListener("htmx:afterSwap", function () {
    applyTheme(resolveTheme());
});
