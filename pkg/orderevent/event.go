package orderevent

type Config struct {
	Brokers []string `env:"BROKERS" envDefault:"localhost:9092"`
	Topic   string   `env:"NOTIFICATIONS_TOPIC" envDefault:"order_status_notifications"`
}

type Event struct {
	EventID  string `json:"event_id"`
	UserID   string `json:"user_id"`
	OrderID  string `json:"order_id"`
	Sequence int64  `json:"sequence"`
	Status   string `json:"status"`
}
