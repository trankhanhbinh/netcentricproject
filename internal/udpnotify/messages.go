package udpnotify

// Message types (contract §6). Every UDP datagram carries exactly one JSON
// object, so there is no framing problem as with TCP: one ReadFromUDP
// returns one whole message.
const (
	TypeSubscribe    = "subscribe"    // C → S, with token
	TypeUnsubscribe  = "unsubscribe"  // C → S, with token
	TypeSubscribed   = "subscribed"   // S → C, ack (may be lost, like any datagram)
	TypeUnsubscribed = "unsubscribed" // S → C, ack
	TypeNewChapter   = "new_chapter"  // S → C, the broadcast
	TypeError        = "error"        // S → C, bad JSON / token / type
)

// Message is one flat envelope for every type; unused fields are omitted.
type Message struct {
	Type    string `json:"type"`
	Token   string `json:"token,omitempty"`
	Error   string `json:"error,omitempty"`
	MangaID string `json:"manga_id,omitempty"`
	Title   string `json:"title,omitempty"`
	Chapter int    `json:"chapter,omitempty"`
}

// maxDatagram is the read buffer size. A subscribe message with a JWT is
// a few hundred bytes; anything larger than this is truncated by the OS and
// then fails to parse.
const maxDatagram = 4096
