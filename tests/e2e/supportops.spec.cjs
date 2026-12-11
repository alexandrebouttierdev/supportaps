const { test, expect } = require("@playwright/test");

test("créer une application et traiter un ticket reçu par l’API", async ({ page, request }, testInfo) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto("/admin");
    await page.locator('input[name="email"]').fill("e2e@example.org");
    await page.locator('input[name="password"]').fill(process.env.SUPPORTOPS_TEST_PASSWORD);
    await page.getByRole("button", { name: /connecter/i }).click();
    await expect(page.getByRole("heading", { name: "File de tickets", exact: true })).toBeVisible();

    await page.getByRole("link", { name: "Applications", exact: true }).click();
    await page.screenshot({ path: testInfo.outputPath("applications-vides.png"), fullPage: true });
    const app = page.locator('form[action="/admin/applications"]');
    await app.locator('input[name="name"]').fill("Support en ligne");
    await app.locator('input[name="slug"]').fill("support-en-ligne");
    await app.locator('input[name="prefix"]').fill("SUP");
    await app.locator('input[name="host"]').fill("portail.example.org");
    await app.getByRole("button").click();

    await page.screenshot({ path: testInfo.outputPath("applications-sombre.png"), fullPage: true });
    await page.getByText("Gestion avancée", { exact: true }).click();
    const apiKeyForm = page.locator('form[action$="/key"]');
    await apiKeyForm.locator("select").selectOption("read,write");
    await apiKeyForm.getByRole("button").click();
    const key = (await page.locator("code").innerText()).trim();
    await expect(page.getByRole("link", { name: /file de tickets/i })).toBeVisible();

    const created = await request.post("/api/v1/tickets", {
        headers: { Authorization: "Bearer " + key, "Idempotency-Key": "parcours-navigateur" },
        data: { email: "client@example.org", subject: "Synchronisation", message: "Synchronisation interrompue." },
    });
    expect(created.status()).toBe(201);
    const ticket = await created.json();
    const answerPath = "/api/v1/tickets/" + ticket.id + "/messages";
    expect((await request.post(answerPath, {
        headers: { Authorization: "Bearer " + key },
        data: { message: "Sans jeton" },
    })).status()).toBe(403);
    expect((await request.post(answerPath, {
        headers: { Authorization: "Bearer " + key, "X-Ticket-Token": ticket.replyToken },
        data: { message: "Informations du client" },
    })).status()).toBe(201);

    await page.getByRole("link", { name: /file de tickets/i }).click();
    await expect(page.getByRole("cell", { name: "Support en ligne", exact: true })).toBeVisible();
    await page.screenshot({ path: testInfo.outputPath("file-sombre.png"), fullPage: true });
    await page.getByRole("button", { name: "Activer le thème clair" }).click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
    await page.screenshot({ path: testInfo.outputPath("file-claire.png"), fullPage: true });
    await page.getByRole("button", { name: "Activer le thème sombre" }).click();
    await page.getByRole("link", { name: /Synchronisation/ }).click();
    await expect(page.getByText("Informations du client")).toBeVisible();
    await page.locator('textarea[name="message"]').fill("Note privée Playwright");
    await page.locator('input[name="internal"]').check();
    await page.locator('form[action*="/reply"]').getByRole("button").click();
    await expect(page.getByText("Note privée Playwright")).toBeVisible();

    await page.locator('form[action*="/status"] select').selectOption("IN_PROGRESS");
    await page.locator('form[action*="/status"]').getByRole("button").click();
    const status = await request.get("/api/v1/tickets/" + ticket.id + "/status", {
        headers: { Authorization: "Bearer " + key },
    });
    expect((await status.json()).status).toBe("IN_PROGRESS");
    const messages = await request.get(answerPath, { headers: { Authorization: "Bearer " + key } });
    expect(await messages.text()).not.toContain("Note privée Playwright");

    await page.screenshot({ path: testInfo.outputPath("ticket-sombre.png"), fullPage: true });
    await page.setViewportSize({ width: 390, height: 844 });
    await page.emulateMedia({ colorScheme: "dark" });
    await expect(page.getByRole("heading", { name: /Synchronisation/ })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Historique des statuts" })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    await page.screenshot({ path: testInfo.outputPath("ticket-mobile.png"), fullPage: true });
});
