package web

func statusLabel(status string) string {
	switch status {
	case "OPEN":
		return "Nouveau"
	case "IN_PROGRESS":
		return "En cours"
	case "WAITING_CUSTOMER":
		return "En attente du client"
	case "WAITING_INTERNAL":
		return "En attente interne"
	case "RESOLVED":
		return "Résolu"
	case "CLOSED":
		return "Fermé"
	case "REOPENED":
		return "Rouvert"
	case "":
		return "—"
	default:
		return status
	}
}

func priorityLabel(priority string) string {
	switch priority {
	case "LOW":
		return "Faible"
	case "NORMAL":
		return "Normale"
	case "HIGH":
		return "Haute"
	case "CRITICAL":
		return "Critique"
	case "":
		return "—"
	default:
		return priority
	}
}

func roleLabel(role string) string {
	switch role {
	case "super":
		return "Super-administrateur"
	case "admin":
		return "Administrateur"
	case "agent":
		return "Agent"
	case "reader":
		return "Lecteur"
	default:
		return role
	}
}
