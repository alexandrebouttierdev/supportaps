# Intégration NestJS

Exécuter cet appel dans un service NestJS après authentification et contrôle
de propriété. Injecter `adminUrl` et `applicationKey` depuis la configuration
serveur. Le même appel fonctionne en JavaScript sans les annotations TypeScript.

```ts
async function reply(
  adminUrl: string,
  applicationKey: string,
  ticketId: string,
  replyToken: string,
  message: string,
): Promise<void> {
  const res = await fetch(
    new URL("/api/v1/tickets/" + encodeURIComponent(ticketId) + "/messages", adminUrl),
    {
      method: "POST",
      headers: {
        Authorization: "Bearer " + applicationKey,
        "X-Ticket-Token": replyToken,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ message }),
      signal: AbortSignal.timeout(10_000),
    },
  )
  if (res.status !== 201) {
    throw new Error("Échec SupportOps (" + res.status + ")")
  }
}
```
