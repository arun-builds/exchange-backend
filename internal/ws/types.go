package ws

// Inbound message types sent by a browser client.

const (
	MethodSubscribe   = "SUBSCRIBE"
	MethodUnsubscribe = "UNSUBSCRIBE"
)

// IncomingMessage is the union of SUBSCRIBE and UNSUBSCRIBE payloads.
// { method: "SUBSCRIBE" | "UNSUBSCRIBE", params: string[] }
type IncomingMessage struct {
	Method string   `json:"method"`
	Params []string `json:"params"`
}

// Outbound message types sent to the browser client.

// OutgoingMessage is the raw JSON forwarded to the client from a Redis pub/sub
// channel. The engine already encodes it correctly (stream + data), so we
// forward it verbatim. This type is only used as documentation; in practice
// we forward json.RawMessage directly.
type OutgoingMessage = []byte
