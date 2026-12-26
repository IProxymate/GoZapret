package domain

import (
	"fmt"
	"strconv"
	"strings"
)

type EngineOptions struct {
	DiscordBlob string `json:"discord_blob,omitempty"`
	GameBlob    string `json:"game_blob,omitempty"`
	YoutubeWS   string `json:"youtube_ws"`
	TCP         string `json:"tcp_ports"`
	UDP         string `json:"udp_ports"`
}

func (o EngineOptions) Defaults() EngineOptions {
	if o.YoutubeWS == "" {
		o.YoutubeWS = "ws-disorder"
	}
	if o.TCP == "" {
		o.TCP = "1024-65535"
	}
	if o.UDP == "" {
		o.UDP = "1024-65535"
	}
	return o
}

func (o EngineOptions) Validate() error {
	switch o.YoutubeWS {
	case "disabled", "ws-disorder", "ws-disorder2", "ws-fake":
	default:
		return fmt.Errorf("неизвестный режим YouTube WS: %s", o.YoutubeWS)
	}
	for _, ports := range []string{o.TCP, o.UDP} {
		for _, item := range strings.Split(ports, ",") {
			parts := strings.Split(item, "-")
			if len(parts) > 2 {
				return fmt.Errorf("неверный диапазон: %s", item)
			}
			last := 0
			for _, part := range parts {
				port, err := strconv.Atoi(part)
				if err != nil || port < 1 || port > 65535 || port < last || strconv.Itoa(port) != part {
					return fmt.Errorf("неверный порт или диапазон: %s", item)
				}
				last = port
			}
		}
	}
	return nil
}
