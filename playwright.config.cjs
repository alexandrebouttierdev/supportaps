const { randomBytes } = require("node:crypto");
const { defineConfig } = require("@playwright/test");

process.env.SUPPORTOPS_TEST_PASSWORD ??= randomBytes(24).toString("base64url");

module.exports = defineConfig({
    testDir: "./tests/e2e",
    fullyParallel: false,
    retries: 0,
    reporter: [["list"], ["junit", { outputFile: "test-results/playwright.xml" }]],
    use: {
        baseURL: "http://127.0.0.1:3100",
        browserName: "chromium",
        launchOptions: { executablePath: process.env.PLAYWRIGHT_CHROMIUM_PATH },
    },
    webServer: {
        command: "sh scripts/e2e-server.sh",
        url: "http://127.0.0.1:3100/ready",
        reuseExistingServer: false,
        timeout: 180_000,
    },
});
