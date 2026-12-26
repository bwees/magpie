package domain

// SlotKey names one device on one agent.
type SlotKey struct {
	Agent  AgentID
	Device string
}
