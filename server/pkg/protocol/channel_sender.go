package protocol

// ChannelSenderContext is optional, per-message attribution for an agent.
// Display names and identifiers are contextual data, not authorization.
type ChannelSenderContext struct {
	Channel       string `json:"channel"`
	SenderNick    string `json:"senderNick,omitempty"`
	SenderID      string `json:"senderId,omitempty"`
	SenderStaffID string `json:"senderStaffId,omitempty"`
	SenderCorpID  string `json:"senderCorpId,omitempty"`
}
