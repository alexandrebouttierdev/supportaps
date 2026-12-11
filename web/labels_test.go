package web

import "testing"

func TestLabels(t *testing.T) {
	if statusLabel("OPEN") != "Nouveau" || statusLabel("IN_PROGRESS") != "En cours" || statusLabel("CUSTOM") != "CUSTOM" || statusLabel("") != "—" {
		t.Fatal(statusLabel("OPEN"), statusLabel("CUSTOM"))
	}
	if priorityLabel("CRITICAL") != "Critique" || priorityLabel("LOW") != "Faible" || roleLabel("agent") != "Agent" || roleLabel("autre") != "autre" {
		t.Fatal(priorityLabel("CRITICAL"), roleLabel("agent"))
	}
}
