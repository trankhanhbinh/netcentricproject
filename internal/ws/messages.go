package ws

import "regexp"

const (
	TypeJoin    = "join"
	TypeLeave   = "leave"
	TypeMessage = "message"

	TypeJoined = "joined"
	TypeLeft   = "left"
	TypeError  = "error"

	ErrCodeInvalidJSON    = "invalid_json"
	ErrCodeUnknownType    = "unknown_type"
	ErrCodeInvalidRoom    = "invalid_room"
	ErrCodeNotInRoom      = "not_in_room"
	ErrCodeRoomMismatch   = "room_mismatch"
	ErrCodeInvalidMessage = "invalid_message"
	ErrCodeMessageTooLong = "message_too_long"

	MaxMessageBytes = 4096
	MaxTextRunes    = 1000
	SendBufferSize  = 32
)

var roomPattern = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// ClientMessage is a JSON frame sent by an authenticated client.
// Sender identity is deliberately not part of the client schema.
type ClientMessage struct {
	Type string `json:"type"`
	Room string `json:"room,omitempty"`
	Text string `json:"text,omitempty"`
}

// ServerMessage is a JSON frame emitted by the Hub.
type ServerMessage struct {
	Type      string `json:"type"`
	Room      string `json:"room,omitempty"`
	Sender    string `json:"sender,omitempty"`
	Text      string `json:"text,omitempty"`
	Timestamp string `json:"timestamp,omitempty"`
	Code      string `json:"code,omitempty"`
	Message   string `json:"message,omitempty"`
}

func validRoom(room string) bool {
	return room == "general" || roomPattern.MatchString(room)
}
