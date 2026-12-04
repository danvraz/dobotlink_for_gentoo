package tui

import (
	"net/http"
	"net/url"

	"github.com/gorilla/websocket"
)

func defaultDial(rawURL string) (*websocket.Conn, *http.Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, nil, err
	}
	dialer := websocket.DefaultDialer
	return dialer.Dial(u.String(), nil)
}
