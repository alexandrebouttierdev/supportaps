# Intégration Go

Le backend authentifie son utilisateur et vérifie la propriété du ticket.
Il transmet ensuite la réponse avec sa clé d’application et le jeton du
ticket, tous deux chargés depuis un stockage serveur.

```go
payload, err := json.Marshal(map[string]string{"message": message})
if err != nil {
    return err
}
req, err := http.NewRequestWithContext(ctx, http.MethodPost,
    adminURL+"/api/v1/tickets/"+url.PathEscape(ticketID)+"/messages",
    bytes.NewReader(payload))
if err != nil {
    return err
}
req.Header.Set("Content-Type", "application/json")
req.Header.Set("Authorization", "Bearer "+applicationKey)
req.Header.Set("X-Ticket-Token", replyToken)
client := &http.Client{Timeout: 10 * time.Second}
res, err := client.Do(req)
if err != nil {
    return err
}
defer res.Body.Close()
if res.StatusCode != http.StatusCreated {
    return fmt.Errorf("réponse SupportOps inattendue : %d", res.StatusCode)
}
return nil
```
