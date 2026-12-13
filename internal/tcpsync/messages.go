package tcpsync

// Message types on the TCP connection (contract §5). Every message is one
// JSON object followed by '\n'.
const (
	TypeAuth            = "auth"             // C → S, must be the first line
	TypeAuthOK          = "auth_ok"          // S → C, carries session_id
	TypeAuthError       = "auth_error"       // S → C, then the server closes
	TypeProgressUpdated = "progress_updated" // S → C, pushed after a PUT
	TypePing            = "ping"             // C → S
	TypePong            = "pong"             // S → C
	TypeError           = "error"            // S → C, e.g. unknown type
)

// Message is one flat envelope for every message type, used by both the
// server and the client. Decode once, then switch on Type; fields that a
// type does not use are left empty and omitted from the JSON.
type Message struct {
	Type      string `json:"type"`
	Token     string `json:"token,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	Error     string `json:"error,omitempty"`
	MangaID   string `json:"manga_id,omitempty"`
	Chapter   *int   `json:"chapter,omitempty"` // pointer: chapter 0 is valid and must still be sent
	Status    string `json:"status,omitempty"`
	Version   int64  `json:"version,omitempty"`
}
