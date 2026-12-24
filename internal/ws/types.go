package ws

// Inbound subscription methods.
const (
	MethodSubscribe   = "SUBSCRIBE"
	MethodUnsubscribe = "UNSUBSCRIBE"
)

// IncomingMessage is the client command shape:
//
//	{"method": "SUBSCRIBE" | "UNSUBSCRIBE", "params": ["trade@BTC-USD"]}
type IncomingMessage struct {
	Method string   `json:"method"`
	Params []string `json:"params"`
}
